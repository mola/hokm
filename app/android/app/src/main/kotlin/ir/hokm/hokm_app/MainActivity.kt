package ir.hokm.hokm_app

import android.media.AudioFormat
import android.media.AudioTrack
import android.os.Build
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

    private val voices = mutableMapOf<Int, AudioTrack>()

    private fun newVoice(): AudioTrack {
        val mono = AudioFormat.CHANNEL_OUT_MONO
        val pcm = AudioFormat.ENCODING_PCM_16BIT
        val minimum = AudioTrack.getMinBufferSize(16000, mono, pcm)
        val format = AudioFormat.Builder().setSampleRate(16000)
            .setChannelMask(mono).setEncoding(pcm).build()
        val size = if (Build.VERSION.SDK_INT >= 31) 9600 else 3200
        return AudioTrack.Builder().setAudioFormat(format)
            .setBufferSizeInBytes(maxOf(minimum, size))
            .setTransferMode(AudioTrack.MODE_STREAM).build().apply {
                if (Build.VERSION.SDK_INT >= 31) setStartThresholdInFrames(1600)
                play()
            }
    }

    private fun closeVoices() {
        voices.values.forEach { it.release() }
        voices.clear()
    }

    override fun cleanUpFlutterEngine(flutterEngine: FlutterEngine) {
        closeVoices()
        super.cleanUpFlutterEngine(flutterEngine)
    }

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)

        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, "ir.hokm/live_audio")
            .setMethodCallHandler { call, result ->
                when (call.method) {
                    "play" -> {
                        val args = call.arguments as List<*>
                        val seat = args[0] as Int
                        val data = args[1] as ByteArray
                        try {
                            val track = voices.getOrPut(seat) { newVoice() }
                            if (track.write(data, 0, data.size, AudioTrack.WRITE_NON_BLOCKING) < 0) {
                                voices.remove(seat)?.release()
                            }
                        } catch (e: RuntimeException) {
                            voices.remove(seat)?.release()
                            result.error("audio", e.message, null)
                            return@setMethodCallHandler
                        }
                    }
                    "close" -> closeVoices()
                    else -> return@setMethodCallHandler result.notImplemented()
                }
                result.success(null)
            }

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
