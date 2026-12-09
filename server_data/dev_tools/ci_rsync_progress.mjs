let latest = ''
let lastPrinted = 0
let buffer = ''
const intervalMs = 15000

const emit = (force = false) => {
  if (!latest) return
  const now = Date.now()
  if (!force && now - lastPrinted < intervalMs) return
  process.stdout.write(`  传输进度: ${latest}\n`)
  lastPrinted = now
  latest = ''
}

process.stdin.setEncoding('utf8')
process.stdin.on('data', chunk => {
  buffer += chunk
  const parts = buffer.split(/[\r\n\0]/)
  buffer = parts.pop() || ''
  for (const part of parts) {
    const line = part.trim()
    if (/%/.test(line)) {
      latest = line.replace(/\s+/g, ' ')
      emit(false)
    }
  }
})
process.stdin.on('end', () => emit(true))
