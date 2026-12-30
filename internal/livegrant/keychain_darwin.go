//go:build darwin && !localtest && cgo

package livegrant

/*
#cgo LDFLAGS: -framework Security -framework CoreFoundation
#include <Security/Security.h>
#include <stdlib.h>
#include <string.h>
static int item(int op, const char *id, void *data, int size) {
 CFMutableDictionaryRef q=CFDictionaryCreateMutable(NULL,0,&kCFTypeDictionaryKeyCallBacks,&kCFTypeDictionaryValueCallBacks);
 CFStringRef name=CFStringCreateWithCString(NULL,id,kCFStringEncodingASCII);
 CFDictionarySetValue(q,kSecClass,kSecClassGenericPassword);
 CFDictionarySetValue(q,kSecAttrService,CFSTR("local.codetinue.live.remember-1"));
 CFDictionarySetValue(q,kSecAttrAccount,name);
 CFDictionarySetValue(q,kSecAttrSynchronizable,kCFBooleanFalse);
 CFRelease(name);
 OSStatus status;
 int n=0;
 if(op==1){
  CFDataRef value=CFDataCreate(NULL,data,size);
  CFDictionarySetValue(q,kSecValueData,value);
  CFRelease(value);
  status=SecItemAdd(q,NULL);
 } else if(op==2){
  CFDictionarySetValue(q,kSecReturnData,kCFBooleanTrue);
  CFTypeRef value=NULL;
  status=SecItemCopyMatching(q,&value);
  if(status==errSecSuccess && value && CFGetTypeID(value)==CFDataGetTypeID()){
   CFIndex count=CFDataGetLength(value);
   if(count>0 && count<=size){ n=(int)count; memcpy(data,CFDataGetBytePtr(value),n); }
  }
  if(value) CFRelease(value);
 } else if(op==4){
  CFMutableDictionaryRef changes=CFDictionaryCreateMutable(NULL,0,&kCFTypeDictionaryKeyCallBacks,&kCFTypeDictionaryValueCallBacks);
  CFDataRef value=CFDataCreate(NULL,data,size);
  CFDictionarySetValue(changes,kSecValueData,value);
  CFRelease(value);
  status=SecItemUpdate(q,changes);
  CFRelease(changes);
 } else {
  status=SecItemDelete(q);
  if(status==errSecItemNotFound)status=errSecSuccess;
 }
 CFRelease(q);
 return status==errSecSuccess?n:-1;
}
*/
import "C"
import "unsafe"

func item(op int, id string, data []byte) int {
	name := C.CString(id)
	defer C.free(unsafe.Pointer(name))
	return int(C.item(C.int(op), name, unsafe.Pointer(unsafe.SliceData(data)), C.int(len(data))))
}
func seal(id string, b []byte) ([]byte, error) {
	if len(b) > 8192 || item(1, id, b) != 0 {
		return nil, ErrStore
	}
	return nil, nil
}
func unseal(id string, b []byte) ([]byte, error) {
	if len(b) != 0 {
		return nil, ErrStore
	}
	buf := make([]byte, 8192)
	n := item(2, id, buf)
	if n <= 0 {
		return nil, ErrStore
	}
	return buf[:n], nil
}
func erase(id string) error {
	if item(3, id, nil) != 0 {
		return ErrStore
	}
	return nil
}

func (s *Store) replace(r Record, b []byte) error {
	if len(r.Payload) != 0 || item(4, r.ID, b) != 0 {
		return ErrStore
	}
	return nil
}
