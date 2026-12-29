import AVFoundation
import ImageIO
import UniformTypeIdentifiers

@main struct Clip {
  static func main() async throws {
    let args=CommandLine.arguments
    guard args.count>=3 else {exit(1)}
    let length=Int(lseek(0,0,SEEK_END))
    guard length>12,length<=512<<20,let memory=mmap(nil,length,PROT_READ,MAP_PRIVATE,0,0),memory != MAP_FAILED else {exit(1)}
    let bytes=Data(bytesNoCopy:memory,count:length,deallocator:.unmap)
    guard ["ftyp","moov","mdat","wide","free"].contains(String(decoding:bytes[4..<8],as:UTF8.self)) else {exit(1)}
    let source=MediaSource(bytes,mov:args[2]==".mov")
    defer {withExtendedLifetime(source) {}}
    let asset=source.asset
    let duration=try await asset.load(.duration).seconds
    guard duration.isFinite,duration>0,duration<=86400,
      let track=try await asset.loadTracks(withMediaType:.video).first else {exit(1)}
    let size=try await track.load(.naturalSize)
    guard size.width>0,size.height>0,size.width*size.height<=33554432 else {exit(1)}
    switch args[1] {
    case "probe": print(max(1,Int((duration*1000).rounded())))
    case "cover":
      let generator=AVAssetImageGenerator(asset:asset)
      generator.appliesPreferredTrackTransform=true
      generator.maximumSize=CGSize(width:320,height:320)
      let image=try await generator.image(at:CMTime(seconds:min(0.5,duration/3),preferredTimescale:600)).image
      for quality in [0.55,0.36,0.2] {
        let buffer=NSMutableData()
        guard let dest=CGImageDestinationCreateWithData(buffer,UTType.jpeg.identifier as CFString,1,nil) else {exit(1)}
        CGImageDestinationAddImage(dest,image,[kCGImageDestinationLossyCompressionQuality:quality] as CFDictionary)
        if CGImageDestinationFinalize(dest),buffer.length<=24000 {
          FileHandle.standardOutput.write(buffer as Data)
          return
        }
      }
      exit(1)
    case "clip":
      guard args.count==5,let index=Int(args[3]),(0..<21600).contains(index),
            Double(index*4)<duration,let session=AVAssetExportSession(asset:asset,presetName:AVAssetExportPreset640x480) else {exit(1)}
      let start=Double(index*4),url=URL(fileURLWithPath:args[4])
      session.timeRange=CMTimeRange(start:CMTime(seconds:start,preferredTimescale:600),
        duration:CMTime(seconds:min(4,duration-start),preferredTimescale:600))
      session.metadata=[]
      session.metadataItemFilter=AVMetadataItemFilter.forSharing()
      session.fileLengthLimit=850000
      session.directoryForTemporaryFiles=url.deletingLastPathComponent()
      try await session.export(to:url,as:.mp4)
      let size=try url.resourceValues(forKeys:[.fileSizeKey]).fileSize ?? 0
      guard size>0,size<=850000 else {exit(1)}
      FileHandle.standardOutput.write(try Data(contentsOf:url))
    default: exit(1)
    }
  }
}
