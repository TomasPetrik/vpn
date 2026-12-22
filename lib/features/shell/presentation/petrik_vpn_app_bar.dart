import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';

import '../../../core/layout/adaptive_layout.dart';
import '../../../core/theme/cyber_shield_colors.dart';
import '../../../core/theme/cyber_shield_theme.dart';
import '../../vpn/presentation/vpn_connect_cubit.dart';

class PetrikVpnAppBar extends StatelessWidget {
  const PetrikVpnAppBar({super.key});

  @override
  Widget build(BuildContext context) {
    final top = MediaQuery.paddingOf(context).top;
    return DecoratedBox(
      decoration: BoxDecoration(
        color: CyberShieldColors.surfaceContainerLowest.withValues(alpha: 0.85),
        boxShadow: [
          BoxShadow(
            color: Colors.black.withValues(alpha: 0.35),
            blurRadius: 20,
            offset: const Offset(0, 4),
          ),
        ],
      ),
      child: AdaptiveLayout.constrainContent(
        context,
        child: Padding(
          padding: EdgeInsets.fromLTRB(
            AdaptiveLayout.pagePadding(context).left,
            top + 6,
            AdaptiveLayout.pagePadding(context).right,
            8,
          ),
          child: BlocBuilder<VpnConnectCubit, VpnConnectState>(
            builder: (context, connect) {
              final connected = connect.isConnected;
              final connecting = connect.isBusy;
              final label = connected
                  ? 'SECURE'
                  : connecting
                      ? 'CONNECTING...'
                      : 'NOT SECURE';
              final color = connected
                  ? CyberShieldColors.tertiary
                  : connecting
                      ? CyberShieldColors.secondaryContainer
                      : CyberShieldColors.onSurfaceVariant;
              final border = connecting
                  ? CyberShieldColors.primary.withValues(alpha: 0.3)
                  : Colors.transparent;
              final bg = connecting
                  ? CyberShieldColors.primary.withValues(alpha: 0.1)
                  : CyberShieldColors.surfaceContainerHigh;

              return Row(
                children: [
                  Image.asset(
                    'assets/branding/header_mark.png',
                    height: 32,
                    width: 32,
                    filterQuality: FilterQuality.high,
                    errorBuilder: (context, error, stackTrace) => const Icon(
                      Icons.shield_outlined,
                      size: 32,
                      color: CyberShieldColors.secondaryContainer,
                    ),
                  ),
                  const SizedBox(width: 10),
                  Text(
                    'PetrikVPN',
                    style: CyberShieldTheme.headlineSm(
                      color: CyberShieldColors.onSurface,
                    ).copyWith(fontWeight: FontWeight.w700),
                  ),
                  const SizedBox(width: 6),
                  Container(
                    padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
                    decoration: BoxDecoration(
                      color: CyberShieldColors.secondaryContainer.withValues(alpha: 0.2),
                      borderRadius: BorderRadius.circular(999),
                    ),
                    child: Text(
                      'FREE',
                      style: CyberShieldTheme.labelBadge(
                        color: CyberShieldColors.secondaryContainer,
                      ),
                    ),
                  ),
                  const Spacer(),
                  Container(
                    padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
                    decoration: BoxDecoration(
                      color: bg,
                      borderRadius: BorderRadius.circular(999),
                      border: Border.all(color: border),
                    ),
                    child: Row(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Container(
                          width: 8,
                          height: 8,
                          decoration: BoxDecoration(
                            shape: BoxShape.circle,
                            color: color,
                          ),
                        ),
                        const SizedBox(width: 6),
                        Text(label, style: CyberShieldTheme.labelBadge(color: color)),
                      ],
                    ),
                  ),
                ],
              );
            },
          ),
        ),
      ),
    );
  }
}

TextStyle petrikVpnPageTitleStyle() {
  return CyberShieldTheme.headlineSm().copyWith(
    fontSize: 24,
    height: 32 / 24,
    letterSpacing: -0.02 * 24,
  );
}
