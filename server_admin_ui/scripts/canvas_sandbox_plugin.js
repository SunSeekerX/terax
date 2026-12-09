import path from 'node:path'
import { build } from 'vite'

// Build the extension runtime as an isolated IIFE, then embed it in an opaque-origin iframe.
// React is only loaded inside that iframe; the canvas and all host UI remain native Vue.
export const canvasSandboxPlugin = () => {
  const name = 'virtual:canvas-sandbox'
  const id = '\0canvas-sandbox'
  const entry = path.resolve('src/client/biz/infinite_canvas/sandbox_runtime.js')
  let compiled
  return {
    name: 'canvas-sandbox',
    resolveId(value) { return value === name ? id : undefined },
    async load(value) {
      if (value !== id) return
      this.addWatchFile(entry)
      if (!compiled) compiled = (async () => {
        const result = await build({ configFile: false, logLevel: 'error', define: { 'process.env.NODE_ENV': '"production"' }, build: { write: false, minify: true, lib: { entry, name: 'CanvasSandbox', formats: ['iife'] } } })
        const outputs = Array.isArray(result) ? result.flatMap((item) => item.output) : result.output
        return outputs.find((item) => item.type === 'chunk').code
      })()
      return `export default ${JSON.stringify(await compiled)}`
    },
    watchChange(value) { if (value === entry) compiled = undefined },
  }
}
