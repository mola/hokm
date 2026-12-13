{{flutter_js}}
{{flutter_build_config}}

// Self-hosted engine assets. The default bootstrap points CanvasKit at
// https://www.gstatic.com/flutter-canvaskit/<revision>/, which is unreachable
// from Iran (and blocked by CORS in some networks), so the app would show a
// blank page. dist/web/canvaskit is shipped by the server instead.
_flutter.loader.load({
  config: {
    canvasKitBaseUrl: "/canvaskit/",
  },
});
