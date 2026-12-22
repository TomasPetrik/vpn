import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:package_info_plus/package_info_plus.dart';
import 'package:url_launcher/url_launcher.dart';

import '../../../core/config/app_config.dart';
import '../../../core/di/injection.dart';
import '../../../core/layout/adaptive_layout.dart';
import '../../../core/storage/secure_store.dart';
import '../../../core/theme/cyber_shield_colors.dart';
import '../../../core/theme/cyber_shield_theme.dart';
import '../../device/data/device_info_source.dart';
import '../../device/domain/device_repository.dart';
import '../../shell/presentation/petrik_vpn_app_bar.dart';
import '../../vpn/presentation/vpn_connect_cubit.dart';

class SettingsPage extends StatelessWidget {
  const SettingsPage({super.key});

  static const _privacyUrl = 'https://petrixon.com/vpn/privacy/';
  static const _termsUrl = 'https://petrixon.com/vpn/terms/';

  @override
  Widget build(BuildContext context) {
    final packageInfo = getIt<PackageInfo>();

    final tablet = AdaptiveLayout.isTablet(context);

    return BlocProvider.value(
      value: getIt<VpnConnectCubit>(),
      child: Scaffold(
        backgroundColor: CyberShieldColors.background,
        body: Column(
          children: [
            if (tablet) const PetrikVpnAppBar(),
            Expanded(
              child: SafeArea(
                top: !tablet,
                child: AdaptiveLayout.constrainContent(
                  context,
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      if (!tablet)
                        ColoredBox(
                          color: CyberShieldColors.background,
                          child: Padding(
                            padding: EdgeInsets.fromLTRB(
                              AdaptiveLayout.pagePadding(context).left,
                              16,
                              AdaptiveLayout.pagePadding(context).right,
                              12,
                            ),
                            child: Text(
                              'Settings',
                              style: petrikVpnPageTitleStyle(),
                            ),
                          ),
                        ),
                      Expanded(
                        child: ListView(
                          padding: EdgeInsets.fromLTRB(
                            AdaptiveLayout.pagePadding(context).left,
                            tablet ? 16 : 4,
                            AdaptiveLayout.pagePadding(context).right,
                            24,
                          ),
                          children: [
                            _settingsBody(context, packageInfo),
                          ],
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }

  static Widget _settingsBody(BuildContext context, PackageInfo packageInfo) {
    final legal = _SettingsSection(
      title: 'Legal & Policies',
      children: [
        _SettingsTile(
          icon: Icons.privacy_tip_outlined,
          title: 'Privacy Policy',
          subtitle: 'How we handle device data',
          onTap: () => _openUrl(context, _privacyUrl),
        ),
        const _SettingsDivider(),
        _SettingsTile(
          icon: Icons.description_outlined,
          title: 'Terms of Use',
          subtitle: 'Service terms and conditions',
          onTap: () => _openUrl(context, _termsUrl),
        ),
      ],
    );

    final support = _SettingsSection(
      title: 'Diagnostics & Support',
      children: [
        _SettingsTile(
          icon: Icons.delete_outline,
          title: 'Request data deletion',
          subtitle: 'Email info@petrixon.com',
          onTap: () => _requestDataDeletion(context),
        ),
        Padding(
          padding: const EdgeInsets.fromLTRB(14, 4, 14, 14),
          child: FilledButton.icon(
            onPressed: () => _sendDiagnosticData(context),
            style: FilledButton.styleFrom(
              backgroundColor: CyberShieldColors.secondaryContainer,
              foregroundColor: CyberShieldColors.onSecondaryContainer,
            ),
            icon: const Icon(Icons.download, size: 18),
            label: const Text('Send diagnostic data'),
          ),
        ),
      ],
    );

    final about = _SettingsSection(
      title: 'App Version & Status',
      children: [
        _SettingsTile(
          icon: Icons.info_outline,
          title: 'App version',
          subtitle: 'v${packageInfo.version}',
        ),
      ],
    );

    if (!AdaptiveLayout.isTablet(context)) {
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          legal,
          const SizedBox(height: 16),
          support,
          const SizedBox(height: 16),
          about,
        ],
      );
    }

    return _TabletSettingsBody(packageInfo: packageInfo);
  }

  static Future<void> _openUrl(BuildContext context, String raw) async {
    final uri = Uri.parse(raw);
    final opened = await launchUrl(uri, mode: LaunchMode.externalApplication);
    if (!opened && context.mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Could not open link')),
      );
    }
  }

  static Future<void> _requestDataDeletion(BuildContext context) async {
    final packageInfo = getIt<PackageInfo>();
    final installationId =
        await getIt<SecureStore>().readInstallationId() ?? 'unknown';
    String platform = Platform.isIOS
        ? 'ios'
        : Platform.isAndroid
            ? 'android'
            : Platform.operatingSystem;
    try {
      final info = await getIt<DeviceInfoSource>().collect();
      if (info.platform.isNotEmpty) platform = info.platform;
    } catch (_) {}

    final body = [
      'Please delete my PetrikVPN device registration data.',
      '',
      'Platform: $platform',
      'App version: ${packageInfo.version} (${packageInfo.buildNumber})',
      'Installation ID: $installationId',
      '',
      'I confirm this request concerns PetrikVPN data deletion.',
    ].join('\n');

    final mailUri = Uri.parse(
      'mailto:info@petrixon.com'
      '?subject=${Uri.encodeComponent('PetrikVPN data deletion request')}'
      '&body=${Uri.encodeComponent(body)}',
    );
    final opened = await launchUrl(mailUri);
    if (!opened && context.mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(
          content: Text('Email info@petrixon.com to request deletion'),
        ),
      );
    }
  }

  static Future<void> _sendDiagnosticData(BuildContext context) async {
    final messenger = ScaffoldMessenger.of(context);
    messenger.showSnackBar(
      const SnackBar(content: Text('Uploading diagnostic data…')),
    );

    try {
      final body = await _buildDiagnosticPayload();
      final result =
          await getIt<DeviceRepository>().submitDiagnostics(body);
      if (!context.mounted) return;
      messenger.hideCurrentSnackBar();
      messenger.showSnackBar(
        SnackBar(content: Text('Sent: ${result.summary}')),
      );
    } catch (_) {
      if (!context.mounted) return;
      messenger.hideCurrentSnackBar();
      messenger.showSnackBar(
        const SnackBar(content: Text('Could not send diagnostic data')),
      );
    }
  }

  static Future<Map<String, dynamic>> _buildDiagnosticPayload() async {
    final packageInfo = getIt<PackageInfo>();
    final config = getIt<AppConfig>();
    final secureStore = getIt<SecureStore>();
    final deviceInfo = await getIt<DeviceInfoSource>().collect();
    final connect = getIt<VpnConnectCubit>().state;
    final installationId = await secureStore.readInstallationId();

    String? userId;
    String? deviceId;
    String? clientIp;
    String? clientCountry;
    try {
      final session = await getIt<DeviceRepository>().me();
      userId = session.userId;
      deviceId = session.deviceId;
      clientIp = session.clientIp;
      clientCountry = session.clientCountry;
    } catch (_) {}

    final log = connect.log
        .map(
          (line) => <String, dynamic>{
            'at': line.at.toUtc().toIso8601String(),
            'message': line.message,
          },
        )
        .toList(growable: false);

    return <String, dynamic>{
      'summary': log.isEmpty
          ? 'Diagnostic report'
          : 'Connect log · ${log.length} lines',
      'meta': <String, dynamic>{
        'generated_at': DateTime.now().toUtc().toIso8601String(),
        'api_base_url': config.apiBaseUrl,
        'dev_mode': config.isDevMode,
      },
      'app': <String, dynamic>{
        'name': packageInfo.appName,
        'version': packageInfo.version,
        'build': packageInfo.buildNumber,
        'package': packageInfo.packageName,
      },
      'device': <String, dynamic>{
        'platform': deviceInfo.platform.isNotEmpty
            ? deviceInfo.platform
            : (Platform.isIOS
                ? 'ios'
                : Platform.isAndroid
                    ? 'android'
                    : Platform.operatingSystem),
        'manufacturer': deviceInfo.manufacturer,
        'model': deviceInfo.model,
        'os_version': deviceInfo.osVersion,
        'physical': deviceInfo.isPhysicalDevice,
        'installation_id': installationId,
        'user_id': userId,
        'device_id': deviceId,
        'client_ip': clientIp,
        'client_country': clientCountry,
      },
      'vpn': <String, dynamic>{
        'phase': connect.phase.name,
        'step': connect.stepLabel,
        'connected': connect.isConnected,
        'server': connect.peer?.server.name,
        'country': connect.peer?.server.countryCode,
        'latency_ms': connect.latencyMs,
        'rx_bytes': connect.rxBytes ?? 0,
        'tx_bytes': connect.txBytes ?? 0,
        'rx_mbps': connect.rxMbps,
        'tx_mbps': connect.txMbps,
        'session_seconds': connect.sessionSeconds,
      },
      'log': log,
    };
  }
}

class _TabletSettingsBody extends StatelessWidget {
  const _TabletSettingsBody({required this.packageInfo});

  final PackageInfo packageInfo;

  @override
  Widget build(BuildContext context) {
    final config = getIt<AppConfig>();
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(
          'Settings',
          style: petrikVpnPageTitleStyle(),
        ),
        const SizedBox(height: 4),
        Text('Application & Legal', style: CyberShieldTheme.bodySm()),
        const SizedBox(height: 20),
        Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Expanded(
              child: Column(
                children: [
                  _TabletCard(
                    icon: Icons.verified_user_outlined,
                    iconColor: CyberShieldColors.secondaryContainer,
                    title: 'App Version & Status',
                    subtitle: 'Client integrity & release channel',
                    trailing: Container(
                      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
                      decoration: BoxDecoration(
                        color: CyberShieldColors.tertiaryContainer.withValues(alpha: 0.25),
                        borderRadius: BorderRadius.circular(999),
                        border: Border.all(
                          color: CyberShieldColors.tertiary.withValues(alpha: 0.3),
                        ),
                      ),
                      child: Text(
                        'Up to date',
                        style: CyberShieldTheme.labelBadge(
                          color: CyberShieldColors.tertiary,
                        ),
                      ),
                    ),
                    child: Container(
                      padding: const EdgeInsets.all(16),
                      decoration: BoxDecoration(
                        color: CyberShieldColors.surfaceContainerLow,
                        borderRadius: BorderRadius.circular(12),
                      ),
                      child: Column(
                        children: [
                          _TabletMetaRow(
                            label: 'Edition',
                            value: 'PetrikVPN FREE',
                          ),
                          const _TabletMetaDivider(),
                          _TabletMetaRow(
                            label: 'Version',
                            value: 'v${packageInfo.version}',
                            valueColor: CyberShieldColors.secondaryContainer,
                          ),
                          const _TabletMetaDivider(),
                          _TabletMetaRow(
                            label: 'Channel',
                            value: config.isDevMode ? 'Development' : 'Production',
                          ),
                        ],
                      ),
                    ),
                  ),
                  const SizedBox(height: 16),
                  _TabletCard(
                    icon: Icons.terminal,
                    iconColor: CyberShieldColors.secondaryContainer,
                    title: 'Diagnostics & Support',
                    subtitle: 'Encrypted telemetry & troubleshooting',
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        Container(
                          padding: const EdgeInsets.all(16),
                          decoration: BoxDecoration(
                            color: CyberShieldColors.surfaceContainerLow,
                            borderRadius: BorderRadius.circular(12),
                          ),
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(
                                'Send diagnostic data',
                                style: CyberShieldTheme.bodySm(
                                  color: CyberShieldColors.onSurface,
                                ).copyWith(
                                  fontSize: 14,
                                  fontWeight: FontWeight.w600,
                                ),
                              ),
                              const SizedBox(height: 4),
                              Text(
                                'Helps us fix connection problems',
                                style: CyberShieldTheme.bodySm(),
                              ),
                            ],
                          ),
                        ),
                        const SizedBox(height: 16),
                        FilledButton.icon(
                          onPressed: () => SettingsPage._sendDiagnosticData(context),
                          style: FilledButton.styleFrom(
                            backgroundColor: CyberShieldColors.secondaryContainer,
                            foregroundColor: CyberShieldColors.onSecondaryContainer,
                          ),
                          icon: const Icon(Icons.download, size: 18),
                          label: const Text('Send diagnostic data'),
                        ),
                        const SizedBox(height: 8),
                        TextButton(
                          onPressed: () => SettingsPage._requestDataDeletion(context),
                          child: Text(
                            'Request data deletion',
                            style: CyberShieldTheme.labelCode(
                              color: CyberShieldColors.onSurfaceVariant,
                            ),
                          ),
                        ),
                      ],
                    ),
                  ),
                ],
              ),
            ),
            const SizedBox(width: 16),
            Expanded(
              child: _TabletCard(
                icon: Icons.gavel,
                iconColor: CyberShieldColors.secondaryContainer,
                title: 'Legal & Policies',
                subtitle: 'Privacy and service terms',
                child: Column(
                  children: [
                    _TabletLegalTile(
                      title: 'Privacy Policy',
                      subtitle: 'How we handle device data',
                      onTap: () => SettingsPage._openUrl(
                        context,
                        SettingsPage._privacyUrl,
                      ),
                    ),
                    const SizedBox(height: 12),
                    _TabletLegalTile(
                      title: 'Terms of Use',
                      subtitle: 'Service terms and conditions',
                      onTap: () => SettingsPage._openUrl(
                        context,
                        SettingsPage._termsUrl,
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ],
        ),
      ],
    );
  }
}

class _TabletCard extends StatelessWidget {
  const _TabletCard({
    required this.icon,
    required this.iconColor,
    required this.title,
    required this.subtitle,
    required this.child,
    this.trailing,
  });

  final IconData icon;
  final Color iconColor;
  final String title;
  final String subtitle;
  final Widget child;
  final Widget? trailing;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        color: CyberShieldColors.surfaceContainer,
        borderRadius: BorderRadius.circular(12),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Container(
                width: 40,
                height: 40,
                alignment: Alignment.center,
                decoration: BoxDecoration(
                  color: CyberShieldColors.surfaceContainerHigh,
                  borderRadius: BorderRadius.circular(12),
                ),
                child: Icon(icon, size: 20, color: iconColor),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      title,
                      style: CyberShieldTheme.bodySm(
                        color: CyberShieldColors.onSurface,
                      ).copyWith(fontSize: 14, fontWeight: FontWeight.w600),
                    ),
                    const SizedBox(height: 2),
                    Text(subtitle, style: CyberShieldTheme.labelCode()),
                  ],
                ),
              ),
              ?trailing,
            ],
          ),
          const SizedBox(height: 16),
          child,
        ],
      ),
    );
  }
}

class _TabletMetaRow extends StatelessWidget {
  const _TabletMetaRow({
    required this.label,
    required this.value,
    this.valueColor,
  });

  final String label;
  final String value;
  final Color? valueColor;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        Expanded(
          child: Text(label, style: CyberShieldTheme.bodySm()),
        ),
        Text(
          value,
          style: CyberShieldTheme.labelCode(
            color: valueColor ?? CyberShieldColors.onSurface,
          ),
        ),
      ],
    );
  }
}

class _TabletMetaDivider extends StatelessWidget {
  const _TabletMetaDivider();

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 12),
      child: Divider(
        height: 1,
        color: CyberShieldColors.outlineVariant.withValues(alpha: 0.35),
      ),
    );
  }
}

class _TabletLegalTile extends StatelessWidget {
  const _TabletLegalTile({
    required this.title,
    required this.subtitle,
    required this.onTap,
  });

  final String title;
  final String subtitle;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: CyberShieldColors.surfaceContainerLow,
      borderRadius: BorderRadius.circular(12),
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(12),
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: Row(
            children: [
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      title,
                      style: CyberShieldTheme.bodySm(
                        color: CyberShieldColors.onSurface,
                      ).copyWith(fontSize: 14, fontWeight: FontWeight.w600),
                    ),
                    const SizedBox(height: 4),
                    Text(subtitle, style: CyberShieldTheme.bodySm()),
                  ],
                ),
              ),
              const Icon(
                Icons.open_in_new,
                size: 18,
                color: CyberShieldColors.secondaryContainer,
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _SettingsSection extends StatelessWidget {
  const _SettingsSection({
    required this.title,
    required this.children,
  });

  final String title;
  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Padding(
          padding: const EdgeInsets.only(left: 4, bottom: 8),
          child: Text(
            title.toUpperCase(),
            style: CyberShieldTheme.labelBadge(),
          ),
        ),
        Container(
          decoration: BoxDecoration(
            color: CyberShieldColors.surfaceContainer,
            borderRadius: BorderRadius.circular(12),
          ),
          child: Column(children: children),
        ),
      ],
    );
  }
}

class _SettingsDivider extends StatelessWidget {
  const _SettingsDivider();

  @override
  Widget build(BuildContext context) {
    return Divider(
      height: 1,
      thickness: 1,
      indent: 58,
      color: CyberShieldColors.outlineVariant.withValues(alpha: 0.35),
    );
  }
}

class _SettingsTile extends StatelessWidget {
  const _SettingsTile({
    required this.icon,
    required this.title,
    required this.subtitle,
    this.onTap,
  });

  final IconData icon;
  final String title;
  final String subtitle;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final chevron = onTap == null
        ? null
        : Icon(
            Icons.chevron_right,
            size: 20,
            color: CyberShieldColors.onSurfaceVariant,
          );

    return Material(
      color: Colors.transparent,
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(12),
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 14),
          child: Row(
            children: [
              Container(
                width: 40,
                height: 40,
                alignment: Alignment.center,
                decoration: BoxDecoration(
                  color: CyberShieldColors.surfaceContainerHigh,
                  borderRadius: BorderRadius.circular(12),
                ),
                child: Icon(
                  icon,
                  size: 20,
                  color: CyberShieldColors.secondaryContainer,
                ),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      title,
                      style: CyberShieldTheme.bodySm(
                        color: CyberShieldColors.onSurface,
                      ).copyWith(
                        fontSize: 14,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                    const SizedBox(height: 2),
                    Text(
                      subtitle,
                      style: CyberShieldTheme.labelCode(),
                    ),
                  ],
                ),
              ),
              ?chevron,
            ],
          ),
        ),
      ),
    );
  }
}
