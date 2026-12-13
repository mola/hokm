package ir.hokm.hokm_app

import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel
import ir.hokm.engine.engine.Engine

/**
 * Serves the Dart side of the rules engine.
 *
 * The Go engine is bound with gomobile, so the whole surface is JSON text in and
 * JSON text out; this class only dispatches by operation name. Keeping the
 * binding this thin means one engine drives the server, the app and (via WASM)
 * the browser, and no rule is ever written twice.
 */
class MainActivity : FlutterActivity() {

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)

        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, CHANNEL)
            .setMethodCallHandler { call, result ->
                if (call.method != "invoke") {
                    result.notImplemented()
                    return@setMethodCallHandler
                }
                val op = call.argument<String>("op").orEmpty()
                val body = call.argument<String>("body") ?: "{}"
                try {
                    val out = when (op) {
                        "games" -> Engine.gamesJSON()
                        "seed" -> Engine.randomSeedJSON()
                        "open" -> Engine.openJSON(body)
                        "apply" -> Engine.applyJSON(body)
                        "view" -> Engine.viewJSON(body)
                        "legal" -> Engine.legalJSON(body)
                        "bot" -> Engine.botJSON(body)
                        "commitment" -> Engine.commitmentJSON(body)
                        "reveal" -> Engine.revealJSON(body)
                        else -> """{"ok":false,"code":"bad_op","error":"unknown op: $op"}"""
                    }
                    result.success(out)
                } catch (t: Throwable) {
                    result.error("engine", t.message ?: "engine failure", null)
                }
            }
    }

    private companion object {
        const val CHANNEL = "ir.hokm/engine"
    }
}
