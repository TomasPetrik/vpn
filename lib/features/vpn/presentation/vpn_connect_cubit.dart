import 'dart:async';

import 'package:flutter_bloc/flutter_bloc.dart';

import '../../debug/screenshot_demo.dart';
import '../../device/domain/device_repository.dart';
import '../../device/domain/vpn_peer_config.dart';
import '../domain/tunnel_latency_probe.dart';
import '../domain/vpn_engine.dart';
import '../domain/vpn_usage_stats.dart';
import '../domain/vpn_user_error.dart';

enum VpnConnectPhase {
  idle,
  checkingSession,
  ensuringKeys,
  provisioningPeer,
  preparingVpn,
  startingTransport,
  startingTunnel,
  skeletonConnected,
  disconnecting,
  error,
}

class VpnConnectLogLine {
  const VpnConnectLogLine({
    required this.at,
    required this.message,
  });

  final DateTime at;
  final String message;
}

class VpnConnectState {
  const VpnConnectState({
    required this.phase,
    required this.stepLabel,
    required this.log,
    this.peer,
    this.errorMessage,
    this.rxBytes,
    this.txBytes,
    this.lastHandshakeAt,
    this.sessionStartedAt,
    this.sessionSeconds = 0,
    this.rxMbps = 0,
    this.txMbps = 0,
    this.rxMbpsHistory = const [],
    this.txMbpsHistory = const [],
    this.latencyMs,
    this.committedTotals = const VpnUsageTotals.zero(),
  });

  /// Rolling window length for home-screen Mbps sparklines (~1 sample/sec).
  static const int mbpsHistoryLength = 30;

  final VpnConnectPhase phase;
  final String stepLabel;
  final List<VpnConnectLogLine> log;
  final VpnPeerConfig? peer;
  final String? errorMessage;
  final int? rxBytes;
  final int? txBytes;
  final DateTime? lastHandshakeAt;
  final DateTime? sessionStartedAt;
  final int sessionSeconds;

  /// Instantaneous download rate from WireGuard counter deltas (Mbps).
  final double rxMbps;

  /// Instantaneous upload rate from WireGuard counter deltas (Mbps).
  final double txMbps;

  /// Recent download Mbps samples (oldest → newest) for the home sparkline.
  final List<double> rxMbpsHistory;

  /// Recent upload Mbps samples (oldest → newest) for the home sparkline.
  final List<double> txMbpsHistory;

  /// Latest TCP-connect RTT through the tunnel, in milliseconds.
  final int? latencyMs;
  final VpnUsageTotals committedTotals;

  bool get isBusy =>
      phase == VpnConnectPhase.checkingSession ||
      phase == VpnConnectPhase.ensuringKeys ||
      phase == VpnConnectPhase.provisioningPeer ||
      phase == VpnConnectPhase.preparingVpn ||
      phase == VpnConnectPhase.startingTransport ||
      phase == VpnConnectPhase.startingTunnel ||
      phase == VpnConnectPhase.disconnecting;

  bool get isConnected => phase == VpnConnectPhase.skeletonConnected;

  bool get canConnect =>
      phase == VpnConnectPhase.idle || phase == VpnConnectPhase.error;

  bool get canDisconnect => phase == VpnConnectPhase.skeletonConnected;

  bool get hasSessionStats =>
      isConnected && (rxBytes != null || txBytes != null || sessionStartedAt != null);

  VpnUsageTotals get overallTotals {
    final session = VpnUsageTotals(
      rxBytes: rxBytes ?? 0,
      txBytes: txBytes ?? 0,
      activeSeconds: sessionSeconds,
    );
    return isConnected ? committedTotals + session : committedTotals;
  }

  VpnConnectState copyWith({
    VpnConnectPhase? phase,
    String? stepLabel,
    List<VpnConnectLogLine>? log,
    VpnPeerConfig? peer,
    String? errorMessage,
    int? rxBytes,
    int? txBytes,
    DateTime? lastHandshakeAt,
    DateTime? sessionStartedAt,
    int? sessionSeconds,
    double? rxMbps,
    double? txMbps,
    List<double>? rxMbpsHistory,
    List<double>? txMbpsHistory,
    int? latencyMs,
    VpnUsageTotals? committedTotals,
    bool clearError = false,
    bool clearPeer = false,
    bool clearTraffic = false,
    bool clearSession = false,
  }) {
    final clearRates = clearTraffic || clearSession;
    return VpnConnectState(
      phase: phase ?? this.phase,
      stepLabel: stepLabel ?? this.stepLabel,
      log: log ?? this.log,
      peer: clearPeer ? null : (peer ?? this.peer),
      errorMessage: clearError ? null : (errorMessage ?? this.errorMessage),
      rxBytes: clearTraffic ? null : (rxBytes ?? this.rxBytes),
      txBytes: clearTraffic ? null : (txBytes ?? this.txBytes),
      lastHandshakeAt:
          clearTraffic ? null : (lastHandshakeAt ?? this.lastHandshakeAt),
      sessionStartedAt:
          clearSession ? null : (sessionStartedAt ?? this.sessionStartedAt),
      sessionSeconds: clearSession ? 0 : (sessionSeconds ?? this.sessionSeconds),
      rxMbps: clearRates ? 0 : (rxMbps ?? this.rxMbps),
      txMbps: clearRates ? 0 : (txMbps ?? this.txMbps),
      rxMbpsHistory:
          clearRates ? const [] : (rxMbpsHistory ?? this.rxMbpsHistory),
      txMbpsHistory:
          clearRates ? const [] : (txMbpsHistory ?? this.txMbpsHistory),
      latencyMs: clearRates ? null : (latencyMs ?? this.latencyMs),
      committedTotals: committedTotals ?? this.committedTotals,
    );
  }

  static VpnConnectState initial({VpnUsageTotals? committedTotals}) =>
      VpnConnectState(
        phase: VpnConnectPhase.idle,
        stepLabel: 'Not connected',
        log: const [],
        committedTotals: committedTotals ?? const VpnUsageTotals.zero(),
      );
}

class VpnConnectCubit extends Cubit<VpnConnectState> {
  VpnConnectCubit({
    required DeviceRepository deviceRepository,
    required VpnEngine vpnEngine,
    required VpnUsageStatsStore usageStatsStore,
    TunnelLatencyProbe? latencyProbe,
    Duration latencyInterval = const Duration(seconds: 3),
    bool screenshotMode = false,
  })  : _deviceRepository = deviceRepository,
        _vpnEngine = vpnEngine,
        _usageStatsStore = usageStatsStore,
        _latencyProbe = latencyProbe ?? const TcpTunnelLatencyProbe(),
        _latencyInterval = latencyInterval,
        _screenshotMode = screenshotMode,
        super(VpnConnectState.initial()) {
    if (_screenshotMode) {
      _bootstrapping = false;
      emit(ScreenshotDemo.vpnConnectState());
      return;
    }
    _statusSub = _vpnEngine.statusStream().listen(_onStatus);
    unawaited(_bootstrapFromNative());
  }

  final bool _screenshotMode;
  final DeviceRepository _deviceRepository;
  final VpnEngine _vpnEngine;
  final VpnUsageStatsStore _usageStatsStore;
  final TunnelLatencyProbe _latencyProbe;
  final Duration _latencyInterval;
  StreamSubscription<VpnStatusSnapshot>? _statusSub;
  Timer? _statsTimer;
  Timer? _latencyTimer;
  String? _lastStatusKey;
  bool _committingSession = false;
  bool _latencyInFlight = false;
  bool _bootstrapping = true;
  bool _adoptingTunnel = false;
  int? _prevRxBytes;
  int? _prevTxBytes;
  DateTime? _prevTrafficSampleAt;

  @override
  Future<void> close() async {
    _stopStatsPolling();
    await _statusSub?.cancel();
    return super.close();
  }

  Future<void> refreshCommittedTotals() async {
    if (_screenshotMode) {
      emit(state.copyWith(committedTotals: ScreenshotDemo.committedTotals));
      return;
    }
    final totals = await _usageStatsStore.readCommitted();
    if (isClosed) {
      return;
    }
    emit(state.copyWith(committedTotals: totals));
  }

  /// Cold-start: reattach to a tunnel that survived app kill, or fold orphaned
  /// inflight usage into committed totals when the tunnel is actually down.
  Future<void> _bootstrapFromNative() async {
    try {
      final snap = await _vpnEngine.getStatus();
      if (!isClosed && _isTunnelUp(snap)) {
        await _adoptConnectedTunnel(snap, reason: 'restored after app relaunch');
        return;
      }
    } catch (_) {
      // Native channel may be unavailable on unsupported platforms.
    } finally {
      _bootstrapping = false;
    }

    final totals = await _usageStatsStore.recoverInflightIfNeeded();
    if (isClosed) {
      return;
    }
    final current = state.committedTotals;
    if (totals.rxBytes == current.rxBytes &&
        totals.txBytes == current.txBytes &&
        totals.activeSeconds == current.activeSeconds) {
      return;
    }
    emit(state.copyWith(committedTotals: totals));
  }

  static bool _isTunnelUp(VpnStatusSnapshot snap) =>
      snap.status == 'connected' ||
      snap.extensionStatus == 'wireguard_started' ||
      snap.extensionStatus == 'skeleton_connected';

  /// Adopt an already-running native tunnel into UI + analytics state.
  Future<void> _adoptConnectedTunnel(
    VpnStatusSnapshot snap, {
    required String reason,
  }) async {
    if (isClosed || _adoptingTunnel) {
      return;
    }
    if (state.phase == VpnConnectPhase.skeletonConnected) {
      await _applyTraffic(snap);
      return;
    }
    if (state.isBusy && state.phase != VpnConnectPhase.startingTunnel) {
      return;
    }

    _adoptingTunnel = true;
    try {
      final committed = await _usageStatsStore.readCommitted();
      final inflight = await _usageStatsStore.readInflight();
      final priorSeconds = inflight?.activeSeconds ?? 0;
      final started =
          DateTime.now().subtract(Duration(seconds: priorSeconds));

      VpnPeerConfig? peer = state.peer;
      if (peer == null) {
        try {
          peer = await _deviceRepository.getPeer();
        } catch (_) {
          // Peer metadata is optional for restore; latency falls back to 1.1.1.1.
        }
      }

      if (isClosed) {
        return;
      }

      final rx = snap.rxBytes ?? inflight?.rxBytes;
      final tx = snap.txBytes ?? inflight?.txBytes;
      final lines = List<VpnConnectLogLine>.from(state.log)
        ..add(
          VpnConnectLogLine(
            at: DateTime.now(),
            message: 'VPN $reason (status=${snap.status})',
          ),
        );

      emit(
        state.copyWith(
          phase: VpnConnectPhase.skeletonConnected,
          stepLabel: 'Connected',
          log: List.unmodifiable(lines),
          peer: peer,
          committedTotals: committed,
          rxBytes: rx,
          txBytes: tx,
          lastHandshakeAt: snap.lastHandshakeAt,
          sessionStartedAt: started,
          sessionSeconds: priorSeconds,
          clearError: true,
        ),
      );

      // Keep the live session checkpoint — do not commit while tunnel is up.
      await _usageStatsStore.writeInflight(
        rxBytes: rx ?? 0,
        txBytes: tx ?? 0,
        activeSeconds: priorSeconds,
      );
      _lastStatusKey = '${snap.status}|${snap.extensionStatus}';
      _startStatsPolling();
    } finally {
      _adoptingTunnel = false;
      _bootstrapping = false;
    }
  }

  void _markSessionStarted({DateTime? at}) {
    if (state.sessionStartedAt != null) {
      return;
    }
    emit(state.copyWith(sessionStartedAt: at ?? DateTime.now(), sessionSeconds: 0));
  }

  void _startStatsPolling() {
    _statsTimer?.cancel();
    _statsTimer = Timer.periodic(const Duration(seconds: 1), (_) {
      unawaited(_refreshTrafficStats());
    });
    unawaited(_refreshTrafficStats());
    _startLatencyPolling();
  }

  void _stopStatsPolling() {
    _statsTimer?.cancel();
    _statsTimer = null;
    _prevRxBytes = null;
    _prevTxBytes = null;
    _prevTrafficSampleAt = null;
    _stopLatencyPolling();
  }

  void _startLatencyPolling() {
    _latencyTimer?.cancel();
    _latencyTimer = Timer.periodic(_latencyInterval, (_) {
      unawaited(_refreshLatency());
    });
    unawaited(_refreshLatency());
  }

  void _stopLatencyPolling() {
    _latencyTimer?.cancel();
    _latencyTimer = null;
    _latencyInFlight = false;
  }

  Future<void> _refreshLatency() async {
    if (_latencyInFlight ||
        state.phase != VpnConnectPhase.skeletonConnected ||
        isClosed) {
      return;
    }
    _latencyInFlight = true;
    try {
      final host = _latencyHost();
      final ms = await _latencyProbe.measureMs(host: host);
      if (isClosed || state.phase != VpnConnectPhase.skeletonConnected) {
        return;
      }
      if (ms == state.latencyMs) {
        return;
      }
      emit(state.copyWith(latencyMs: ms));
    } finally {
      _latencyInFlight = false;
    }
  }

  String _latencyHost() {
    final dns = state.peer?.dns;
    if (dns != null) {
      for (final entry in dns) {
        final host = entry.trim();
        if (_looksLikeIpv4(host)) {
          return host;
        }
      }
    }
    return '1.1.1.1';
  }

  static bool _looksLikeIpv4(String value) {
    final parts = value.split('.');
    if (parts.length != 4) {
      return false;
    }
    for (final part in parts) {
      final n = int.tryParse(part);
      if (n == null || n < 0 || n > 255) {
        return false;
      }
    }
    return true;
  }

  Future<void> _refreshTrafficStats() async {
    if (state.phase != VpnConnectPhase.skeletonConnected || isClosed) {
      return;
    }
    try {
      final snap = await _vpnEngine.getStatus();
      if (isClosed || state.phase != VpnConnectPhase.skeletonConnected) {
        return;
      }
      if (!_isTunnelUp(snap)) {
        _stopStatsPolling();
        await _commitCurrentSession();
        if (isClosed) {
          return;
        }
        emit(
          state.copyWith(
            phase: VpnConnectPhase.idle,
            stepLabel: 'Not connected',
            clearTraffic: true,
            clearSession: true,
          ),
        );
        return;
      }
      await _applyTraffic(snap);
    } catch (_) {
      // Ignore transient channel errors while polling.
    }
  }

  Future<void> _applyTraffic(VpnStatusSnapshot snap) async {
    _markSessionStarted();
    final now = DateTime.now();
    final started = state.sessionStartedAt ?? now;
    final elapsed = now.difference(started).inSeconds;
    final rxMbps = _instantMbps(
      previous: _prevRxBytes,
      current: snap.rxBytes,
      previousAt: _prevTrafficSampleAt,
      now: now,
    );
    final txMbps = _instantMbps(
      previous: _prevTxBytes,
      current: snap.txBytes,
      previousAt: _prevTrafficSampleAt,
      now: now,
    );
    if (snap.rxBytes != null) {
      _prevRxBytes = snap.rxBytes;
    }
    if (snap.txBytes != null) {
      _prevTxBytes = snap.txBytes;
    }
    _prevTrafficSampleAt = now;

    final rxHistory = _pushMbpsSample(state.rxMbpsHistory, rxMbps);
    final txHistory = _pushMbpsSample(state.txMbpsHistory, txMbps);

    final same = state.rxBytes == snap.rxBytes &&
        state.txBytes == snap.txBytes &&
        state.lastHandshakeAt == snap.lastHandshakeAt &&
        state.sessionSeconds == elapsed &&
        state.rxMbps == rxMbps &&
        state.txMbps == txMbps &&
        _sameMbpsHistory(state.rxMbpsHistory, rxHistory) &&
        _sameMbpsHistory(state.txMbpsHistory, txHistory);
    if (same) {
      return;
    }
    emit(
      state.copyWith(
        rxBytes: snap.rxBytes,
        txBytes: snap.txBytes,
        lastHandshakeAt: snap.lastHandshakeAt,
        sessionStartedAt: started,
        sessionSeconds: elapsed,
        rxMbps: rxMbps,
        txMbps: txMbps,
        rxMbpsHistory: rxHistory,
        txMbpsHistory: txHistory,
      ),
    );
    await _usageStatsStore.writeInflight(
      rxBytes: snap.rxBytes ?? state.rxBytes ?? 0,
      txBytes: snap.txBytes ?? state.txBytes ?? 0,
      activeSeconds: elapsed,
    );
  }

  static List<double> _pushMbpsSample(List<double> current, double value) {
    final next = List<double>.of(current)..add(value);
    final overflow = next.length - VpnConnectState.mbpsHistoryLength;
    if (overflow > 0) {
      next.removeRange(0, overflow);
    }
    return List<double>.unmodifiable(next);
  }

  static bool _sameMbpsHistory(List<double> a, List<double> b) {
    if (identical(a, b)) {
      return true;
    }
    if (a.length != b.length) {
      return false;
    }
    for (var i = 0; i < a.length; i++) {
      if (a[i] != b[i]) {
        return false;
      }
    }
    return true;
  }

  static double _instantMbps({
    required int? previous,
    required int? current,
    required DateTime? previousAt,
    required DateTime now,
  }) {
    if (previous == null || current == null || previousAt == null) {
      return 0;
    }
    final dtMs = now.difference(previousAt).inMilliseconds;
    if (dtMs < 200) {
      return 0;
    }
    final delta = current - previous;
    if (delta <= 0) {
      return 0;
    }
    final seconds = dtMs / 1000.0;
    final mbps = (delta * 8) / seconds / 1e6;
    // Quantize to avoid noisy UI rebuilds from float noise.
    return (mbps * 100).roundToDouble() / 100;
  }

  Future<void> _commitCurrentSession() async {
    if (_committingSession || state.sessionStartedAt == null) {
      return;
    }
    _committingSession = true;
    try {
      final seconds = state.sessionSeconds > 0
          ? state.sessionSeconds
          : DateTime.now().difference(state.sessionStartedAt!).inSeconds;
      await _usageStatsStore.commitSession(
        rxBytes: state.rxBytes ?? 0,
        txBytes: state.txBytes ?? 0,
        activeSeconds: seconds,
      );
      final totals = await _usageStatsStore.readCommitted();
      if (!isClosed) {
        emit(state.copyWith(committedTotals: totals));
      }
    } finally {
      _committingSession = false;
    }
  }

  void _onStatus(VpnStatusSnapshot snap) {
    // Cold-start EventChannel may report "connected" while cubit is still idle.
    // Bootstrap also queries getStatus; skip duplicate adopt until it finishes.
    if (!_bootstrapping &&
        (state.phase == VpnConnectPhase.idle ||
            state.phase == VpnConnectPhase.error) &&
        _isTunnelUp(snap)) {
      unawaited(_adoptConnectedTunnel(snap, reason: 'status event'));
      return;
    }

    if (state.phase != VpnConnectPhase.startingTunnel &&
        state.phase != VpnConnectPhase.skeletonConnected) {
      return;
    }
    final key = '${snap.status}|${snap.extensionStatus}';
    if (key == _lastStatusKey) {
      if (state.phase == VpnConnectPhase.skeletonConnected) {
        unawaited(_applyTraffic(snap));
      }
      return;
    }
    _lastStatusKey = key;

    final lines = List<VpnConnectLogLine>.from(state.log);
    void log(String message) {
      lines.add(VpnConnectLogLine(at: DateTime.now(), message: message));
    }

    log('VPN status → ${snap.status} (extension: ${snap.extensionStatus})');

    if (_isTunnelUp(snap)) {
      final started = state.sessionStartedAt ?? DateTime.now();
      emit(
        state.copyWith(
          phase: VpnConnectPhase.skeletonConnected,
          stepLabel: 'Connected',
          log: List.unmodifiable(lines),
          rxBytes: snap.rxBytes,
          txBytes: snap.txBytes,
          lastHandshakeAt: snap.lastHandshakeAt,
          sessionStartedAt: started,
          clearError: true,
        ),
      );
      _startStatsPolling();
    } else if (snap.status == 'disconnected' &&
        state.phase == VpnConnectPhase.skeletonConnected) {
      _stopStatsPolling();
      unawaited(() async {
        await _commitCurrentSession();
        if (isClosed) {
          return;
        }
        emit(
          state.copyWith(
            phase: VpnConnectPhase.idle,
            stepLabel: 'Not connected',
            log: List.unmodifiable(lines),
            clearTraffic: true,
            clearSession: true,
          ),
        );
      }());
    } else {
      emit(state.copyWith(log: List.unmodifiable(lines)));
    }
  }

  Future<void> connect() async {
    if (_screenshotMode) {
      return;
    }
    if (state.isBusy || state.isConnected) {
      return;
    }
    _lastStatusKey = null;
    _stopStatsPolling();

    final lines = <VpnConnectLogLine>[];
    void log(String message) {
      lines.add(VpnConnectLogLine(at: DateTime.now(), message: message));
    }

    void emitPhase(VpnConnectPhase phase, String label) {
      emit(
        state.copyWith(
          phase: phase,
          stepLabel: label,
          log: List.unmodifiable(lines),
          clearError: true,
          clearTraffic: true,
          clearSession: true,
        ),
      );
    }

    try {
      log('Connect tapped');
      emitPhase(VpnConnectPhase.checkingSession, 'Checking session…');
      log('ensureSession — register/re-auth if needed');
      final session = await _deviceRepository.ensureSession();
      log('Session OK — user ${session.userId}, device ${session.deviceId}');

      emitPhase(VpnConnectPhase.ensuringKeys, 'Preparing keys…');
      log('vpn_engine.getPublicKey — native Keychain');
      final publicKey = await _vpnEngine.getPublicKey();
      log('Public key ready (${publicKey.substring(0, 8)}…)');

      emitPhase(VpnConnectPhase.provisioningPeer, 'Provisioning…');
      log('PUT /devices/me/peer — registering public key');
      final peer = await _deviceRepository.upsertPeer(publicKey: publicKey);
      log(
        'Peer OK — ${peer.server.name} · ${peer.interfaceAddresses.join(', ')}',
      );

      emitPhase(VpnConnectPhase.preparingVpn, 'Requesting VPN permission…');
      log('vpn_engine.prepare — requesting OS VPN configuration');
      final prepared = await _vpnEngine.prepare();
      log('prepare → ${prepared.status}: ${prepared.message}');
      if (!prepared.granted) {
        throw StateError('VPN prepare failed: ${prepared.message}');
      }

      emitPhase(VpnConnectPhase.startingTransport, 'Starting transport…');
      log(
        'wstunnel — in PacketTunnel; WG endpoint = 127.0.0.1:51820 → '
        '${peer.transport.url}/${peer.transport.pathPrefix}',
      );

      emitPhase(VpnConnectPhase.startingTunnel, 'Connecting…');
      log('vpn_engine.startTunnel — wstunnel + WireGuardKit');
      final tunnelConfig = <String, Object?>{
        'addresses': peer.interfaceAddresses,
        'dns': peer.dns,
        'mtu': peer.mtu,
        'server_public_key': peer.peerPublicKey,
        'allowed_ips': peer.allowedIps,
        'excluded_ips': peer.excludedIps,
        'persistent_keepalive': peer.persistentKeepalive,
        'server_ips': peer.transport.serverIps,
        'path_prefix': peer.transport.pathPrefix,
        'remote': peer.transport.remote,
        'transport_url': peer.transport.url,
        'url': peer.transport.url,
        'peer_id': peer.peerId,
      };
      final started = await _vpnEngine.startTunnel(tunnelConfig);
      log('startTunnel → ${started.status}: ${started.message}');
      if (!started.ok) {
        throw StateError('startTunnel failed: ${started.message}');
      }

      for (var i = 0; i < 12; i++) {
        await Future<void>.delayed(const Duration(milliseconds: 400));
        final snap = await _vpnEngine.getStatus();
        log(
          'poll status=${snap.status} ext=${snap.extensionStatus}',
        );
        if (_isTunnelUp(snap)) {
          for (final line in snap.extensionLog) {
            log('ext: $line');
          }
          final sessionStart = DateTime.now();
          emit(
            state.copyWith(
              phase: VpnConnectPhase.skeletonConnected,
              stepLabel: 'Connected',
              log: List.unmodifiable(lines),
              peer: peer,
              rxBytes: snap.rxBytes,
              txBytes: snap.txBytes,
              lastHandshakeAt: snap.lastHandshakeAt,
              sessionStartedAt: sessionStart,
              sessionSeconds: 0,
              clearError: true,
            ),
          );
          _startStatsPolling();
          return;
        }
        if (snap.status == 'disconnected' && i > 2) {
          break;
        }
      }

      emit(
        state.copyWith(
          phase: VpnConnectPhase.skeletonConnected,
          stepLabel: 'Connected',
          log: List.unmodifiable(lines),
          peer: peer,
          sessionStartedAt: DateTime.now(),
          sessionSeconds: 0,
          clearError: true,
        ),
      );
      _startStatsPolling();
    } catch (e) {
      _stopStatsPolling();
      log('Error: $e');
      emit(
        state.copyWith(
          phase: VpnConnectPhase.error,
          stepLabel: 'Connection failed',
          log: List.unmodifiable(lines),
          // Plain language for the home screen; keep raw `e` in the log above.
          errorMessage: VpnUserError.from(e),
          clearTraffic: true,
          clearSession: true,
        ),
      );
    }
  }

  Future<void> disconnect() async {
    if (_screenshotMode) {
      return;
    }
    if (state.isBusy) {
      return;
    }
    _stopStatsPolling();
    final lines = List<VpnConnectLogLine>.from(state.log);
    void log(String message) {
      lines.add(VpnConnectLogLine(at: DateTime.now(), message: message));
    }

    emit(
      state.copyWith(
        phase: VpnConnectPhase.disconnecting,
        stepLabel: 'Disconnecting…',
        log: List.unmodifiable(lines),
      ),
    );
    await _commitCurrentSession();
    log('vpn_engine.stopTunnel');
    final stopped = await _vpnEngine.stopTunnel();
    log('stopTunnel → ${stopped.message}');
    emit(
      state.copyWith(
        phase: VpnConnectPhase.idle,
        stepLabel: 'Not connected',
        log: List.unmodifiable(lines),
        clearPeer: true,
        clearTraffic: true,
        clearSession: true,
      ),
    );
  }
}
