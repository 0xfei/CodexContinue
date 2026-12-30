// The preview never orders a window on screen and never launches a transport.
private var previewExpanded=false
@main private enum Render {
    @MainActor static func main() throws {
        app.setActivationPolicy(.prohibited)
        if let expected=UserDefaults.standard.string(forKey:"ExpectUI") {
            let chinese=expected == "zh"
            precondition(useChinese == chinese, "Unexpected localization: \(Bundle.main.preferredLocalizations)")
            precondition(Step.approve.copy.3 == (chinese ? "允许连接" : "Allow connection"))
            precondition(Step.qr.copy.0 == (chinese ? "连接 iPhone" : "Connect your iPhone"))
            precondition(HomeState.linked.text.hasPrefix(chinese ? "已授权" : "One device authorized."))
            print("PASS localization", expected)
        }
        let dir=URL(fileURLWithPath:CommandLine.arguments[1])
        let preview="DEMO ONLY. INVALID. "+String(repeating:"X",count:404)
        func save(_ name:String,_ w:NSWindow) throws {
            precondition(!w.isVisible)
            for id in [NSWindow.ButtonType.closeButton,.miniaturizeButton,.zoomButton] {
                guard let button=w.standardWindowButton(id) else {fatalError("missing native button")}
                precondition(!button.isHidden && button.isEnabled)
            }
            let view=w.contentView!.superview!
            view.layoutSubtreeIfNeeded()
            view.displayIfNeeded()
            let rep=view.bitmapImageRepForCachingDisplay(in:view.bounds)!
            view.cacheDisplay(in:view.bounds,to:rep)
            try rep.representation(using:.png,properties:[:])!.write(to:dir.appendingPathComponent(name+".png"))
            precondition(!w.isVisible)
        }
        let client=LiveMac()
        let test=Channel(label:"7C3A")
        for state in HomeState.allCases {
            client.current=state == .linked ? test:nil
            client.render(state)
            precondition(client.home.frame.width >= 432)
            try save(state.rawValue,client.home)
        }
        test.expires=Date().addingTimeInterval(1110)
        test.lastSeen=Date().addingTimeInterval(-8)
        client.current=test
        client.render(.linked)
        let compact=client.home.frame
        client.selectTab(.devices)
        precondition(client.home.frame.height==compact.height && client.current === test && client.home.frame.width==compact.width)
        try save("devices",client.home)
        test.remembered=true
        precondition(HomeTab.allCases == [.install, .devices])
        client.render(.linked)
        try save("remembered",client.home)
        test.remembered=false
        test.lastSeen=Date().addingTimeInterval(-180)
        client.render(.linked)
        try save("quiet",client.home)
        client.handle(test,"activity","")
        precondition(abs(test.lastSeen.timeIntervalSinceNow)<2)
        client.handle(test,"ended","")
        precondition(client.current==nil)
        try save("empty",client.home)
        client.selectTab(.install)
        precondition(client.home.frame.height==compact.height && client.tab == .install)
        print("PASS installation and devices only · inactive · refresh · end")
        test.mode="remember"
        client.pending=test
        client.handle(test,"qr","cc-live-4:"+preview)
        let w=client.panel!
        try save("qr",w)
        let qrFrame=w.frame
        client.handle(test,"compare","ABCDEF 1234")
        precondition(client.panel === w && client.comparing && w.frame==qrFrame,"QR \(qrFrame), compare \(w.frame)")
        try save("approve",w)
        precondition(nativeAccessDisclosure.contains(useChinese ? "自动审批" : "automatic review"))
        temporaryPair=true
        client.show(.approve,"ABCDEF 1234",nil)
        try save("approve-temporary",w)
        temporaryPair=false
        previewExpanded=true
        client.show(.approve,"ABCDEF 1234",nil)
        previewExpanded=false
        precondition(client.panel === w)
        try save("more",w)
        let stableFrame=w.frame
        client.show(.approve,"ABCDEF 1234",nil)
        let confirm=(w.contentViewController as! NSHostingController<FirstPairCard>).rootView.action
        confirm(true)
        confirm(true)
        try test.input.fileHandleForWriting.close()
        let decision=test.input.fileHandleForReading.readDataToEndOfFile()
        precondition(decision == Data("allow-native\n".utf8) && !client.comparing)
        print("PASS a single native grant after explicit confirmation")
        RunLoop.main.run(until:Date().addingTimeInterval(0.4))
        precondition(w.frame==stableFrame,"expected \(stableFrame), actual \(w.frame)")
        precondition(client.panel === w)
        try save("connecting",w)
        let started=Date()
        client.handle(test,"active",String(Int64(Date().addingTimeInterval(1200).timeIntervalSince1970*1000)))
        precondition(client.panel === w)
        try save("active",w)
        RunLoop.main.run(until:started.addingTimeInterval(1.2))
        try save("active-2",w)
        RunLoop.main.run(until:started.addingTimeInterval(2.2))
        try save("active-1",w)
        precondition(w.frame==stableFrame,"expected \(stableFrame), actual \(w.frame)")
        RunLoop.main.run(until:started.addingTimeInterval(2.8))
        precondition(client.panel === w)
        RunLoop.main.run(until:started.addingTimeInterval(3.3))
        precondition(client.panel == nil && client.current === test && !test.stopped)
        print("PASS one native pairing window · three system controls · visible state at 2.8s · dismissed by 3.3s · session retained")
        let other=Channel()
        client.pending=other
        client.handle(other,"qr","cc-live-4:"+preview)
        _=client.windowShouldClose(client.panel!)
        precondition(client.panel == nil && client.current === test && !test.stopped && other.stopped)
        client.pending=Channel()
        _=client.windowShouldClose(client.home)
        precondition(client.pending == nil && client.current === test)
        client.show(.active,"",nil)
        _=client.windowShouldClose(client.panel!)
        precondition(client.panel == nil && client.current === test && !test.stopped)
        print("PASS offscreen only · close before and after connection · no new grant on cancel")
        // Two harmless pipe readers stand in for the active and pending transports.
        let channels=[Channel(),Channel()]
        for c in channels {
            c.task.executableURL=URL(fileURLWithPath:"/bin/cat")
            c.task.standardInput=c.input
            c.task.standardOutput=FileHandle.nullDevice
            try c.task.run()
        }
        client.current=channels[0]
        client.pending=channels[1]
        client.uninstall()
        let timeout=Date().addingTimeInterval(3)
        while client.tearingDown && Date()<timeout {RunLoop.main.run(until:Date().addingTimeInterval(0.05))}
        precondition(client.current == nil && client.pending == nil && client.state == .removed)
        precondition(channels.allSatisfy{$0.stopped && !$0.task.isRunning})
        print("PASS uninstall · both active and pending channels stopped · inline completion")

    }
}
