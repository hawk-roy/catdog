import { isLocalWeChatDevelopment } from '../config.js'

// These are the six scripted simulator points after the Go service's GCJ-02 conversion.
const demoRoutePoints = new Set([
  '30.648045,104.075960',
  '30.648225,104.076150',
  '30.648466,104.076371',
  '30.648676,104.076160',
  '30.648495,104.075910',
  '30.648185,104.075740',
])

export function demoTrackerAddress({ latitude, longitude }) {
  if (!isLocalWeChatDevelopment()) return ''
  const point = `${latitude.toFixed(6)},${longitude.toFixed(6)}`
  return demoRoutePoints.has(point) ? '四川省成都市锦江区王家坝街建银大厦附近（模拟）' : ''
}
