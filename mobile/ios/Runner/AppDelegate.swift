import Flutter
import UIKit
#if canImport(FoundationModels)
import FoundationModels
#endif

@main
@objc class AppDelegate: FlutterAppDelegate, FlutterImplicitEngineDelegate {
  private var localChannel: FlutterMethodChannel?

  override func application(
    _ application: UIApplication,
    didFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]?
  ) -> Bool {
    return super.application(application, didFinishLaunchingWithOptions: launchOptions)
  }

  func didInitializeImplicitFlutterEngine(_ engineBridge: FlutterImplicitEngineBridge) {
    GeneratedPluginRegistrant.register(with: engineBridge.pluginRegistry)
    let channel = FlutterMethodChannel(
      name: "com.metarhub.community/local",
      binaryMessenger: engineBridge.applicationRegistrar.messenger()
    )
    localChannel = channel
    channel.setMethodCallHandler { call, result in
      guard call.method == "summarize" else {
        result(FlutterMethodNotImplemented)
        return
      }
      guard let prompt = call.arguments as? String, !prompt.isEmpty, prompt.utf16.count <= 6800 else {
        result(FlutterError(code: "invalid", message: nil, details: nil))
        return
      }
      #if canImport(FoundationModels)
      if #available(iOS 26.0, *), SystemLanguageModel.default.isAvailable {
        Task { @MainActor in
          do {
            let session = LanguageModelSession()
            let answer = try await session.respond(to: prompt)
            result(answer.content)
          } catch { result(nil) }
        }
        return
      }
      #endif
      result(nil)
    }
  }
}
