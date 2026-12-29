import AVFoundation
import UniformTypeIdentifiers

// AVFoundation can seek only within the supplied bytes. No paths or external tracks.
final class MediaSource: NSObject, AVAssetResourceLoaderDelegate {
  let asset: AVURLAsset
  let data: Data
  private let kind: UTType
  init(_ data: Data, mov: Bool = false) {
    self.data = data
    kind = mov ? .quickTimeMovie : .mpeg4Movie
    let url = URL(string:"ct-media://local/preview." + (mov ? "mov" : "mp4"))!
    asset = AVURLAsset(url:url, options:[AVURLAssetReferenceRestrictionsKey:0xffff])
    super.init()
    asset.resourceLoader.setDelegate(self, queue: DispatchQueue(label:"app.codetinue.media"))
  }

  func resourceLoader(_ loader: AVAssetResourceLoader, shouldWaitForLoadingOfRequestedResource r: AVAssetResourceLoadingRequest) -> Bool {
    guard r.request.url == asset.url else {return false}
    if let info=r.contentInformationRequest {
      info.contentType=kind.identifier
      info.contentLength=Int64(data.count)
      info.isByteRangeAccessSupported=true
    }
    if let request=r.dataRequest {
      let offset=Int(request.currentOffset)
      guard offset>=0,offset<=data.count,request.requestedLength>=0 else {return false}
      let length=request.requestsAllDataToEndOfResource ? data.count-offset : min(data.count-offset,request.requestedLength)
      var start=offset
      while !r.isCancelled && start<offset+length {
        let end=min(offset+length,start+262144)
        request.respond(with:data.subdata(in:start..<end))
        start=end
      }
    }
    if !r.isCancelled {r.finishLoading()}
    return true
  }
}
