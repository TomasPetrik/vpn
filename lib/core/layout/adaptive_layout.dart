import 'package:flutter/material.dart';

/// Breakpoint aligned with Material «medium» width (typical tablet).
abstract final class AdaptiveLayout {
  static const double tabletBreakpoint = 600;

  static bool isTablet(BuildContext context) {
    return MediaQuery.sizeOf(context).shortestSide >= tabletBreakpoint;
  }

  static EdgeInsets pagePadding(BuildContext context) {
    return EdgeInsets.symmetric(
      horizontal: isTablet(context) ? 32 : 20,
    );
  }

  static double contentMaxWidth(BuildContext context) {
    if (!isTablet(context)) {
      return double.infinity;
    }
    return 1024;
  }

  static Widget constrainContent(BuildContext context, {required Widget child}) {
    return Align(
      alignment: Alignment.topCenter,
      child: ConstrainedBox(
        constraints: BoxConstraints(
          maxWidth: contentMaxWidth(context),
        ),
        child: child,
      ),
    );
  }
}