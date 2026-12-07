const markerWidth = 36
const markerHeight = 42
const pixelRatio = 2
const centerX = markerWidth / 2
const centerY = 18
const avatarRadius = 14.4
const cacheLimit = 3
let markerStorage
let fileSequence = 0

export function createTrackerMarkerRenderer() {
  const cache = new Map()
  let disposed = false

  function discard(avatarPath) {
    removeMarkerFile(markerStorage?.fs, cache.get(avatarPath)?.filePath)
    cache.delete(avatarPath)
  }

  function render(avatarPath) {
    if (disposed || !avatarPath || typeof wx === 'undefined') return Promise.resolve(null)
    const cached = cache.get(avatarPath)
    if (cached) {
      cache.delete(avatarPath)
      cache.set(avatarPath, cached)
      return cached.promise
    }

    const entry = {}
    cache.set(avatarPath, entry)
    if (cache.size > cacheLimit) discard(cache.keys().next().value)

    const isCurrent = () => !disposed && cache.get(avatarPath) === entry
    entry.promise = renderMarkerFile(wx, avatarPath, isCurrent).then((filePath) => {
      if (!isCurrent()) {
        removeMarkerFile(markerStorage?.fs, filePath)
        return null
      }
      entry.filePath = filePath
      return filePath
    }).catch(() => {
      if (isCurrent()) discard(avatarPath)
      return null
    })
    return entry.promise
  }

  function dispose() {
    disposed = true
    for (const avatarPath of cache.keys()) discard(avatarPath)
  }

  return { render, dispose }
}

async function renderMarkerFile(api, avatarPath, isCurrent) {
  const width = markerWidth * pixelRatio
  const height = markerHeight * pixelRatio
  const canvas = api.createOffscreenCanvas({ type: '2d', width, height })
  const context = canvas.getContext('2d')
  const avatar = await loadImage(canvas, avatarPath)
  if (!isCurrent()) return null

  context.scale(pixelRatio, pixelRatio)
  drawMarker(context, avatar)
  const { data } = context.getImageData(0, 0, width, height)
  const { fs, directory } = getMarkerStorage(api)
  const filePath = `${directory}/${Date.now()}-${++fileSequence}.png`
  fs.writeFileSync(filePath, encodePng(width, height, data))
  return filePath
}

function loadImage(canvas, source) {
  return new Promise((resolve, reject) => {
    const image = canvas.createImage()
    let settled = false
    const timer = setTimeout(() => finish(new Error('Avatar load timed out')), 2500)

    function finish(error) {
      if (settled) return
      settled = true
      clearTimeout(timer)
      if (error || !image.width || !image.height) reject(error || new Error('Invalid avatar image'))
      else resolve(image)
    }

    image.onload = () => finish()
    image.onerror = () => finish(new Error('Avatar could not be loaded'))
    try {
      image.src = source
    } catch (error) {
      finish(error)
    }
  })
}

function drawMarker(context, avatar) {
  context.fillStyle = '#c6532e'
  context.beginPath()
  context.moveTo(centerX - 5.6, 31)
  context.lineTo(centerX + 5.6, 31)
  context.lineTo(centerX, markerHeight)
  context.closePath()
  context.fill()

  context.fillStyle = 'rgba(80, 43, 28, 0.18)'
  context.beginPath()
  context.arc(centerX, centerY + 0.8, 16.8, 0, Math.PI * 2)
  context.fill()

  context.fillStyle = '#fffdfa'
  context.beginPath()
  context.arc(centerX, centerY, 16.5, 0, Math.PI * 2)
  context.fill()

  context.beginPath()
  context.arc(centerX, centerY, avatarRadius, 0, Math.PI * 2)
  context.clip()
  const side = Math.min(avatar.width, avatar.height)
  const diameter = avatarRadius * 2
  context.drawImage(avatar, (avatar.width - side) / 2, (avatar.height - side) / 2, side, side,
    centerX - avatarRadius, centerY - avatarRadius, diameter, diameter)
}

function getMarkerStorage(api) {
  if (markerStorage) return markerStorage
  const fs = api.getFileSystemManager()
  const directory = `${api.env.USER_DATA_PATH}/catdog-tracker-markers`
  try {
    fs.mkdirSync(directory)
  } catch {
    fs.accessSync(directory)
  }

  // These files are regenerated on demand and may remain after a forced close.
  for (const filename of fs.readdirSync(directory)) {
    if (/^\d+-\d+\.png$/.test(filename)) removeMarkerFile(fs, `${directory}/${filename}`)
  }
  markerStorage = { fs, directory }
  return markerStorage
}

function removeMarkerFile(fs, filePath) {
  if (!filePath) return
  try {
    fs.unlinkSync(filePath)
  } catch {
    // An already-removed file has no effect on subsequent renders.
  }
}

// OffscreenCanvas provides pixels on WeChat. Use one uncompressed DEFLATE block
// because this fixed, small RGBA image stays below the 65,535-byte block limit.
function encodePng(width, height, pixels) {
  const header = new Uint8Array(13)
  const headerView = new DataView(header.buffer)
  headerView.setUint32(0, width)
  headerView.setUint32(4, height)
  header[8] = 8
  header[9] = 6 // RGBA

  const rowSize = width * 4
  const scanlineSize = rowSize + 1
  const scanlines = new Uint8Array(scanlineSize * height)
  for (let row = 0; row < height; row++) {
    scanlines.set(pixels.subarray(row * rowSize, (row + 1) * rowSize), row * scanlineSize + 1)
  }

  const compressed = new Uint8Array(scanlines.length + 11)
  const deflateView = new DataView(compressed.buffer)
  compressed.set([0x78, 0x01, 0x01]) // zlib header and final uncompressed block
  deflateView.setUint16(3, scanlines.length, true)
  deflateView.setUint16(5, ~scanlines.length & 0xffff, true)
  compressed.set(scanlines, 7)
  let a = 1
  let b = 0
  for (const byte of scanlines) {
    a = (a + byte) % 65521
    b = (b + a) % 65521
  }
  deflateView.setUint32(compressed.length - 4, (b << 16) | a)

  const parts = [
    new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    pngChunk('IHDR', header),
    pngChunk('IDAT', compressed),
    pngChunk('IEND', new Uint8Array()),
  ]
  const png = new Uint8Array(parts.reduce((length, part) => length + part.length, 0))
  let offset = 0
  for (const part of parts) {
    png.set(part, offset)
    offset += part.length
  }
  return png.buffer
}

function pngChunk(type, data) {
  const bytes = new Uint8Array(data.length + 12)
  const view = new DataView(bytes.buffer)
  view.setUint32(0, data.length)
  for (let i = 0; i < 4; i++) bytes[4 + i] = type.charCodeAt(i)
  bytes.set(data, 8)

  let crc = 0xffffffff
  for (const byte of bytes.subarray(4, bytes.length - 4)) {
    crc ^= byte
    for (let i = 0; i < 8; i++) {
      crc = crc & 1 ? (crc >>> 1) ^ 0xedb88320 : crc >>> 1
    }
  }
  view.setUint32(bytes.length - 4, crc ^ 0xffffffff)
  return bytes
}
