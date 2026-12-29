import Foundation
import ImageIO
import UniformTypeIdentifiers

// Decode just the first frame. No source properties or metadata are copied.
let full=CommandLine.arguments.last=="preview"
let data=FileHandle.standardInput.readDataToEndOfFile()
guard data.count<=32<<20,let src=CGImageSourceCreateWithData(data as CFData,nil),
  let type=CGImageSourceGetType(src),["public.png","public.jpeg","public.heic","org.webmproject.webp"].contains(type as String),
  let properties=CGImageSourceCopyPropertiesAtIndex(src,0,nil) as? [CFString:Any],
  let width=properties[kCGImagePropertyPixelWidth] as? Int,
  let height=properties[kCGImagePropertyPixelHeight] as? Int,
  width>0,height>0,width<=32768,height<=32768,width*height<=100000000 else {exit(1)}
for size in full ? [2048,1440,1024] : [160,128,96] {
  let opts:[CFString:Any]=[kCGImageSourceCreateThumbnailFromImageAlways:true,kCGImageSourceCreateThumbnailWithTransform:true,
                           kCGImageSourceThumbnailMaxPixelSize:size,kCGImageSourceShouldCacheImmediately:true]
  guard let img=CGImageSourceCreateThumbnailAtIndex(src,0,opts as CFDictionary) else {exit(1)}
  let bytes=NSMutableData()
  guard let dst=CGImageDestinationCreateWithData(bytes,UTType.jpeg.identifier as CFString,1,nil) else {exit(1)}
  CGImageDestinationAddImage(dst,img,[kCGImageDestinationLossyCompressionQuality:full ? 0.86:0.56] as CFDictionary)
  if CGImageDestinationFinalize(dst),bytes.length <= (full ? 1300000:12000) {
    FileHandle.standardOutput.write(bytes as Data)
    exit(0)
  }
}
exit(1)
