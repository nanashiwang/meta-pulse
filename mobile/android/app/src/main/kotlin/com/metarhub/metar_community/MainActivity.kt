package com.metarhub.metar_community

import com.google.mlkit.genai.common.FeatureStatus
import com.google.mlkit.genai.prompt.Generation
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeout

class MainActivity : FlutterActivity() {
    private val localTasks = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private var bridge: MethodChannel? = null

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        bridge = MethodChannel(flutterEngine.dartExecutor.binaryMessenger, "com.metarhub.community/local")
        bridge?.setMethodCallHandler { call, reply ->
            when (call.method) {
                "summarize" -> {
                    val prompt = call.arguments as? String
                    if (prompt.isNullOrBlank() || prompt.length > 6800) {
                        reply.error("invalid", null, null)
                    } else {
                        localTasks.launch {
                            // Never request an on-demand model download or network completion.
                            val text = runCatching {
                                withTimeout(40000L) {
                                    val model = Generation.getClient()
                                    try {
                                        if (model.checkStatus() == FeatureStatus.AVAILABLE) {
                                            model.generateContent(prompt).candidates.firstOrNull()?.text
                                        } else null
                                    } finally { model.close() }
                                }
                            }.getOrNull()
                            reply.success(text)
                        }
                    }
                }
                "openCompanion" -> {
                    val launched = runCatching {
                        val intent = packageManager.getLaunchIntentForPackage("com.nanashiwang.yuanhengmobile")
                        if (intent == null) false else { startActivity(intent); true }
                    }.getOrDefault(false)
                    reply.success(launched)
                }
                else -> reply.notImplemented()
            }
        }
    }

    override fun cleanUpFlutterEngine(flutterEngine: FlutterEngine) {
        bridge?.setMethodCallHandler(null)
        bridge = null
        localTasks.cancel()
        super.cleanUpFlutterEngine(flutterEngine)
    }
}
