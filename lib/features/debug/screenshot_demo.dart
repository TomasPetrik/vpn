import 'dart:math' as math;

import '../servers/domain/vpn_server.dart';
import '../device/domain/device_registration.dart';
import '../device/domain/vpn_peer_config.dart';
import '../device/presentation/bootstrap_cubit.dart';
import '../vpn/domain/usage_series.dart';
import '../vpn/domain/vpn_usage_stats.dart';
import '../vpn/presentation/vpn_connect_cubit.dart';

/// Temporary Home/Stats mock data for screenshots only.
/// Active solely when `--dart-define=SCREENSHOT_MODE=true`.
abstract final class ScreenshotDemo {
  static const germanyServer = VpnServer(
    id: 'de-frankfurt',
    name: 'Germany',
    countryCode: 'DE',
    city: 'Frankfurt',
    status: 'online',
  );

  static const sessionSeconds = 30 * 60 + 47;
  static const latencyMs = 28;
  static const rxMbps = 42.6;
  static const txMbps = 8.30;

  static final int rxBytes = (808 * 1024 * 1024).round();
  static final int txBytes = (107 * 1024 * 1024).round();

  static const serverIp = '49.13.24.118';

  /// 30-day screenshot totals from the Stats reference capture.
  static const statsRxBytes = 7500087286;
  static const statsTxBytes = 1256277934;
  static const statsActiveSeconds = 97 * 3600 + 60;

  static VpnUsageTotals get committedTotals => VpnUsageTotals(
        rxBytes: statsRxBytes,
        txBytes: statsTxBytes,
        activeSeconds: statsActiveSeconds - sessionSeconds,
      );

  static UsageSeries usageSeries(String range) {
    switch (range) {
      case '24h':
        return _hourlySeries();
      case '7d':
        return _dailySeries(range: '7d', days: 7, end: DateTime.utc(2025, 11, 20));
      case 'all':
        return _monthlySeries();
      case '30d':
      default:
        return _dailySeries(range: '30d', days: 30, end: DateTime.utc(2025, 11, 20));
    }
  }

  static const _downloadShape = <double>[
    0.38, 0.46, 0.52, 0.58, 0.64, 0.70, 0.76, 0.86, 1.00, 0.98,
    0.82, 0.74, 0.68, 0.62, 0.56, 0.50, 0.42, 0.28, 0.18, 0.12,
    0.10, 0.12, 0.16, 0.20, 0.26, 0.34, 0.44, 0.58, 0.66, 0.62,
  ];

  static UsageSeries _dailySeries({
    required String range,
    required int days,
    required DateTime end,
  }) {
    final start = end.subtract(Duration(days: days - 1));
    final shape = days == 30
        ? _downloadShape
        : [
            for (var i = 0; i < days; i++)
              _downloadShape[(i * (_downloadShape.length - 1) / (days - 1)).round()],
          ];
    final rx = _scale(shape, days == 30 ? statsRxBytes : (statsRxBytes * days / 30).round());
    final tx = _scale(shape, days == 30 ? statsTxBytes : (statsTxBytes * days / 30).round());
    const weekdays = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'];
    final points = <UsagePoint>[];
    for (var i = 0; i < days; i++) {
      final t = start.add(Duration(days: i));
      final y = t.year.toString().padLeft(4, '0');
      final m = t.month.toString().padLeft(2, '0');
      final d = t.day.toString().padLeft(2, '0');
      points.add(
        UsagePoint(
          date: '$y-$m-$d',
          label: weekdays[t.weekday - 1],
          rxBytes: rx[i],
          txBytes: tx[i],
        ),
      );
    }
    return UsageSeries(
      range: range,
      points: points,
      totalRxBytes: rx.fold<int>(0, (a, b) => a + b),
      totalTxBytes: tx.fold<int>(0, (a, b) => a + b),
    );
  }

  static UsageSeries _hourlySeries() {
    final end = DateTime.utc(2025, 11, 20, 23);
    final start = end.subtract(const Duration(hours: 23));
    final shape = [
      for (var i = 0; i < 24; i++) 0.35 + 0.65 * (0.5 + 0.5 * math.sin(i / 2.4)),
    ];
    final rxTotal = (statsRxBytes / 30).round();
    final txTotal = (statsTxBytes / 30).round();
    final rx = _scale(shape, rxTotal);
    final tx = _scale(shape, txTotal);
    final points = <UsagePoint>[];
    for (var i = 0; i < 24; i++) {
      final t = start.add(Duration(hours: i));
      final hh = t.hour.toString().padLeft(2, '0');
      points.add(
        UsagePoint(
          date: '${t.toIso8601String().substring(0, 13)}:00:00',
          label: '$hh:00',
          rxBytes: rx[i],
          txBytes: tx[i],
        ),
      );
    }
    return UsageSeries(
      range: '24h',
      points: points,
      totalRxBytes: rxTotal,
      totalTxBytes: txTotal,
    );
  }

  static UsageSeries _monthlySeries() {
    const months = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
    final shape = <double>[
      0.42, 0.48, 0.55, 0.62, 0.70, 0.78, 0.86, 0.92, 0.80, 0.74, 1.00, 0.88,
    ];
    final rxTotal = statsRxBytes * 8;
    final txTotal = statsTxBytes * 8;
    final rx = _scale(shape, rxTotal);
    final tx = _scale(shape, txTotal);
    final points = <UsagePoint>[
      for (var i = 0; i < 12; i++)
        UsagePoint(
          date: '2025-${(i + 1).toString().padLeft(2, '0')}-01',
          label: months[i],
          rxBytes: rx[i],
          txBytes: tx[i],
        ),
    ];
    return UsageSeries(
      range: 'all',
      points: points,
      totalRxBytes: rxTotal,
      totalTxBytes: txTotal,
    );
  }

  static List<int> _scale(List<double> shape, int total) {
    final sum = shape.fold<double>(0, (a, b) => a + b);
    final values = [for (final v in shape) ((v / sum) * total).round()];
    final drift = total - values.fold<int>(0, (a, b) => a + b);
    values[values.length - 1] += drift;
    return values;
  }

  static VpnPeerConfig get peer => VpnPeerConfig(
        peerId: 'screenshot-demo',
        server: germanyServer,
        interfaceAddresses: const ['10.66.0.2/32'],
        dns: const ['1.1.1.1'],
        mtu: 1280,
        peerPublicKey: 'screenshot-demo-key',
        allowedIps: const ['0.0.0.0/0', '::/0'],
        excludedIps: const [],
        persistentKeepalive: 25,
        transport: const VpnTransportConfig(
          type: 'wstunnel',
          url: '',
          pathPrefix: '',
          remote: '',
          serverIps: [serverIp],
        ),
      );

  static List<double> _sparkline(double center, {required double spread}) {
    const n = VpnConnectState.mbpsHistoryLength;
    final rnd = math.Random(42);
    return List<double>.generate(n, (i) {
      final wave = math.sin(i / 1.55) * spread * 0.72;
      final ripple = math.sin(i / 0.82) * spread * 0.28;
      final noise = (rnd.nextDouble() - 0.5) * spread * 0.18;
      return (center + wave + ripple + noise).clamp(center * 0.42, center * 1.48);
    });
  }

  static VpnConnectState vpnConnectState() => VpnConnectState(
        phase: VpnConnectPhase.skeletonConnected,
        stepLabel: 'Connected',
        log: const [],
        peer: peer,
        rxBytes: rxBytes,
        txBytes: txBytes,
        lastHandshakeAt: DateTime.now(),
        sessionStartedAt: DateTime.now().subtract(
          const Duration(seconds: sessionSeconds),
        ),
        sessionSeconds: sessionSeconds,
        rxMbps: rxMbps,
        txMbps: txMbps,
        rxMbpsHistory: _sparkline(rxMbps, spread: 12),
        txMbpsHistory: _sparkline(txMbps, spread: 2.5),
        latencyMs: latencyMs,
        committedTotals: committedTotals,
      );

  static BootstrapRegistered bootstrapRegistered() => BootstrapRegistered(
        const DeviceRegistration(
          userId: 'screenshot-user',
          deviceId: 'screenshot-device',
          created: false,
        ),
      );
}