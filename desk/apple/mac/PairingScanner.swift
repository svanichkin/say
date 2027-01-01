import AVFoundation
import SwiftUI
import Vision

/// Use the Mac camera directly. Neither the video nor unrelated QR codes
/// are sent to the menu.
struct MacPairingScanner: View {
    let done: (String?) -> Void
    @State private var authorized = AVCaptureDevice.authorizationStatus(for: .video)
    @State private var failed = false
    @State private var finished = false

    var body: some View {
        VStack(spacing: 16) {
            if authorized == .authorized && !failed && !finished {
                Text(MenusPairingHint())
                MacCodeCamera(found: finish, failed: { failed = true })
                    .aspectRatio(1.5, contentMode: .fit)
                    .frame(maxWidth: 640)
                    .clipShape(RoundedRectangle(cornerRadius: 12))
            } else if authorized == .notDetermined {
                ProgressView()
            } else {
                Text(MenusPairingCameraError())
            }
        }
        .padding(20)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .modifier(ScrollingBackdrop())
        .task {
            if authorized == .notDetermined {
                _ = await AVCaptureDevice.requestAccess(for: .video)
                authorized = AVCaptureDevice.authorizationStatus(for: .video)
            }
        }
    }

    private func finish(_ value: String?) {
        guard !finished else { return }
        finished = true
        done(value)
    }
}

private struct MacCodeCamera: NSViewRepresentable {
    let found: (String) -> Void
    let failed: () -> Void

    final class Reader: NSObject, AVCaptureVideoDataOutputSampleBufferDelegate {
        let session = AVCaptureSession()
        let queue = DispatchQueue(label: "say.mac.qr")
        let camera: MacCodeCamera
        private var last = 0.0
        var active = true // main queue only

        init(_ camera: MacCodeCamera) { self.camera = camera }

        func start() {
            queue.async { [self] in
                let output = AVCaptureVideoDataOutput()
                guard let device = AVCaptureDevice.default(for: .video),
                      let input = try? AVCaptureDeviceInput(device: device),
                      session.canAddInput(input) else { return fail() }
                session.addInput(input)
                guard session.canAddOutput(output) else { return fail() }
                output.alwaysDiscardsLateVideoFrames = true
                output.setSampleBufferDelegate(self, queue: queue)
                session.addOutput(output)
                session.startRunning()
                if !session.isRunning { fail() }
            }
        }

        private func fail() {
            DispatchQueue.main.async { [self] in if active { camera.failed() } }
        }

        func captureOutput(_ output: AVCaptureOutput, didOutput sample: CMSampleBuffer, from connection: AVCaptureConnection) {
            let now = ProcessInfo.processInfo.systemUptime
            guard now - last >= 0.2 else { return }
            last = now
            let request = VNDetectBarcodesRequest()
            request.symbologies = [.qr]
            try? VNImageRequestHandler(cmSampleBuffer: sample, options: [:]).perform([request])
            for code in request.results ?? [] {
                guard let link = code.payloadStringValue, MenusPairingCode(link) else { continue }
                DispatchQueue.main.async { [self] in if active { camera.found(link) } }
                return
            }
        }
    }

    func makeCoordinator() -> Reader { Reader(self) }

    func makeNSView(context: Context) -> NSView {
        let view = NSView()
        let layer = AVCaptureVideoPreviewLayer(session: context.coordinator.session)
        layer.videoGravity = .resizeAspectFill
        view.layer = layer
        view.wantsLayer = true
        context.coordinator.start()
        return view
    }

    func updateNSView(_ view: NSView, context: Context) {}

    static func dismantleNSView(_ view: NSView, coordinator: Reader) {
        coordinator.active = false
        coordinator.queue.async { coordinator.session.stopRunning() }
    }
}
