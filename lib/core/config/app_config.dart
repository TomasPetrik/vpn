class AppConfig {
  const AppConfig({
    required this.apiBaseUrl,
    required this.isDevMode,
    required this.isScreenshotMode,
  });

  final String apiBaseUrl;
  final bool isDevMode;

  /// Temporary mock data for Home/Stats screenshots only.
  /// Enable with `--dart-define=SCREENSHOT_MODE=true`. Default is off.
  final bool isScreenshotMode;

  static AppConfig fromEnvironment() {
    const url = String.fromEnvironment(
      'API_BASE_URL',
      defaultValue: 'https://vpn.radarcut.com',
    );
    const devMode = bool.fromEnvironment('DEV_MODE', defaultValue: false);
    const screenshotMode =
        bool.fromEnvironment('SCREENSHOT_MODE', defaultValue: false);
    return AppConfig(
      apiBaseUrl: url,
      isDevMode: devMode,
      isScreenshotMode: screenshotMode,
    );
  }
}
