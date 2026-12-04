export function selectAvatarPhoto() {
  return new Promise((resolve, reject) => {
    const options = { count: 1, sourceType: ['album'], sizeType: ['compressed'], fail: reject }
    // #ifdef MP-WEIXIN
    uni.chooseMedia({
      ...options,
      mediaType: ['image'],
      success: ({ tempFiles }) => resolve(tempFiles?.[0]?.tempFilePath),
    })
    // #endif
    // #ifndef MP-WEIXIN
    uni.chooseImage({
      ...options,
      success: ({ tempFilePaths }) => resolve(tempFilePaths?.[0]),
    })
    // #endif
  })
}

export function resizeAvatarPhoto(path) {
  if (typeof uni.getImageInfo !== 'function' || typeof uni.compressImage !== 'function') {
    return path
  }

  return new Promise((resolve) => {
    uni.getImageInfo({
      src: path,
      success: ({ width, height }) => {
        if (Math.max(width, height) <= 1024) {
          resolve(path)
          return
        }
        const dimensions = width >= height ? { compressedWidth: 1024 } : { compressedHeight: 1024 }
        uni.compressImage({
          ...dimensions,
          src: path,
          quality: 86,
          success: ({ tempFilePath }) => resolve(tempFilePath || path),
          fail: () => resolve(path),
        })
      },
      fail: () => resolve(path),
    })
  })
}
