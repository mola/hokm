import 'dart:js_interop';
import 'dart:js_interop_unsafe';

@JS('navigator.clipboard')
external JSObject? get _clipboard;

@JS('navigator.clipboard.writeText')
external JSPromise<JSAny?> _writeText(JSString text);

@JS('document.createElement')
external JSObject _createElement(JSString tag);

@JS('document.execCommand')
external JSBoolean _exec(JSString command);

@JS('document.body.appendChild')
external JSAny? _append(JSObject node);

@JS('document.body.removeChild')
external JSAny? _remove(JSObject node);

@JS('document.activeElement')
external JSObject? get _active;

/// Old-style copy for pages the browser refuses a clipboard API to: a
/// hidden text area, "copy" on it, then focus handed back to where it was.
bool _legacyCopy(String text) {
  final focused = _active;
  final area = _createElement('textarea'.toJS);
  area.setProperty('value'.toJS, text.toJS);
  final style = area.getProperty<JSObject>('style'.toJS);
  style.setProperty('position'.toJS, 'fixed'.toJS);
  style.setProperty('opacity'.toJS, '0'.toJS);
  _append(area);
  area.callMethod<JSAny?>('focus'.toJS);
  area.callMethod<JSAny?>('select'.toJS);
  final ok = _exec('copy'.toJS).toDart;
  _remove(area);
  focused?.callMethod<JSAny?>('focus'.toJS);
  return ok;
}

Future<bool> copyTextWeb(String text) async {
  if (_clipboard != null) {
    try {
      await _writeText(text.toJS).toDart;
      return true;
    } catch (_) {
      // The browser refused the modern API (no user gesture, permissions);
      // the old-style copy below is tried next.
    }
  }
  try {
    return _legacyCopy(text);
  } catch (_) {
    return false;
  }
}
