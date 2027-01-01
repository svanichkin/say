import SwiftUI
import AVFoundation
import Api

/// Camera metadata stays on the phone. Only a Say pairing link is returned
/// to the menu, where the user still has to confirm it.
struct PairingScanner: View {
    var embedded = false
    let done: (String?) -> Void
    @State private var camera = AVCaptureDevice.authorizationStatus(for: .video)
    @State private var unavailable = false
    @State private var finished = false
    @Environment(\.scenePhase) private var phase

    var body: some View {
        ZStack {
            Color.black.ignoresSafeArea()
            if camera == .authorized && !unavailable && phase == .active && !finished {
                PairingCamera(found: finish, failed: { unavailable = true })
                    .ignoresSafeArea()
            }
            VStack(spacing: 24) {
                if !embedded {
                    HStack {
                        Spacer()
                        Button { finish(nil) } label: {
                            Image(systemName: "xmark.circle.fill").font(.title).padding(10)
                        }
                        .accessibilityLabel(CallviewSettingsCancel())
                    }
                }
                Spacer()
                if camera == .denied || camera == .restricted || unavailable {
                    Text(MenusPairingCameraError()).font(.headline)
                    if camera == .denied {
                        Button(CallviewSettingsOpen()) { openSystemSettings() }
                            .buttonStyle(.borderedProminent)
                    }
                    Spacer()
                } else {
                    Text(MenusPairingHint())
                        .multilineTextAlignment(.center)
                        .padding()
                        .background(.black.opacity(0.72), in: RoundedRectangle(cornerRadius: 16))
                }
            }
            .foregroundStyle(.white)
            .padding()
        }
        .task {
            if camera == .notDetermined {
                _ = await AVCaptureDevice.requestAccess(for: .video)
                camera = AVCaptureDevice.authorizationStatus(for: .video)
            }
        }
        .onChange(of: phase) { state in
            if state == .active { camera = AVCaptureDevice.authorizationStatus(for: .video) }
        }
    }

    private func finish(_ link: String?) {
        guard !finished else { return }
        finished = true
        done(link)
    }
}

private struct PairingCamera: UIViewRepresentable {
    let found: (String) -> Void
    let failed: () -> Void

    final class Preview: UIView {
        override class var layerClass: AnyClass { AVCaptureVideoPreviewLayer.self }
        var preview: AVCaptureVideoPreviewLayer { layer as! AVCaptureVideoPreviewLayer }
        override func layoutSubviews() {
            super.layoutSubviews()
            guard let orientation = window?.windowScene?.interfaceOrientation,
                  let connection = preview.connection, connection.isVideoOrientationSupported,
                  let video = AVCaptureVideoOrientation(rawValue: orientation.rawValue) else { return }
            connection.videoOrientation = video
        }
    }

    final class Coordinator: NSObject, AVCaptureMetadataOutputObjectsDelegate {
        let session = AVCaptureSession()
        let queue = DispatchQueue(label: "ru.at.say.pairing.camera")
        let camera: PairingCamera
        var active = true // read and written on the main queue

        init(_ camera: PairingCamera) { self.camera = camera }

        func start() {
            queue.async { [self] in
                let output = AVCaptureMetadataOutput()
                guard let device = AVCaptureDevice.default(.builtInWideAngleCamera, for: .video, position: .back),
                      let input = try? AVCaptureDeviceInput(device: device),
                      session.canAddInput(input) else { return fail() }
                session.addInput(input)
                guard session.canAddOutput(output) else { return fail() }
                session.addOutput(output)
                guard output.availableMetadataObjectTypes.contains(.qr) else { return fail() }
                output.setMetadataObjectsDelegate(self, queue: .main)
                output.metadataObjectTypes = [.qr]
                session.startRunning()
                if !session.isRunning { fail() }
            }
        }

        private func fail() {
            DispatchQueue.main.async { [self] in if active { camera.failed() } }
        }

        func stop() {
            guard active else { return }
            active = false
            queue.async { [self] in session.stopRunning() }
        }

        func metadataOutput(_ output: AVCaptureMetadataOutput, didOutput objects: [AVMetadataObject],
                            from connection: AVCaptureConnection) {
            guard active else { return }
            for case let code as AVMetadataMachineReadableCodeObject in objects {
                guard let link = code.stringValue, MenusPairingCode(link) else { continue }
                stop()
                camera.found(link)
                return
            }
        }
    }

    func makeCoordinator() -> Coordinator { Coordinator(self) }
    func makeUIView(context: Context) -> Preview {
        let view = Preview()
        view.preview.videoGravity = .resizeAspectFill
        view.preview.session = context.coordinator.session
        context.coordinator.start()
        return view
    }
    func updateUIView(_ view: Preview, context: Context) {}
    static func dismantleUIView(_ view: Preview, coordinator: Coordinator) {
        coordinator.stop()
        view.preview.session = nil
    }
}
