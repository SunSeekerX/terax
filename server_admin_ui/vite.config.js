import { fileURLToPath, URL } from 'node:url'
import crypto from 'node:crypto'
import fs from 'node:fs'
import path from 'node:path'
import { createRequire } from 'node:module'
import { defineConfig, loadEnv } from 'vite'

import vue from '@vitejs/plugin-vue'
import AutoImport from 'unplugin-auto-import/vite'
import UnoCSS from 'unocss/vite'
import { createSvgIconsPlugin } from 'vite-plugin-svg-icons'
import setupExtend from 'unplugin-vue-setup-extend-plus/vite'
import compression from 'vite-plugin-compression'
import { DateTime } from 'luxon'
import { nodePolyfills } from 'vite-plugin-node-polyfills'
import { filterBuildPlugins } from './scripts/build_plugins.js'
import { canvasSandboxPlugin } from './scripts/canvas_sandbox_plugin.js'
import { iconifySubsetPlugin } from './scripts/iconify_subset_plugin.js'
import { privateSourceMapsPlugin } from './scripts/private_sourcemaps.js'
const require = createRequire(import.meta.url)

// https://vitejs.dev/config/
export default defineConfig(({ mode, command }) => {
  const env = loadEnv(mode, process.cwd())
  const isBuild = command.includes('build')
  const isProduction = mode === 'production'
  const { VITE_APP_ENV, VITE_BUILD_COMPRESS, VITE_PROXY_GO_HOST, VITE_UPLOAD_DIR, VITE_DEV_HOST } = env
  const proxyGo = VITE_PROXY_GO_HOST || 'http://127.0.0.1:9811'
  // /upload 静态资源目录:dev 由 vite 直接读磁盘(对齐生产 nginx alias),不经任何后端
  const uploadDir = VITE_UPLOAD_DIR || path.resolve(process.cwd(), '../server_data/shared/uploads')

  // 读取 package.json 版本号,注入运行时供界面显示
  const pkgVersion = JSON.parse(fs.readFileSync(path.resolve(process.cwd(), 'package.json'), 'utf-8')).version
  // 集合 info.json 的 total 可能与实际 icons 不一致,只注入实际数量,不打包完整 SVG 对象.
  const iconCounts = Object.fromEntries(['lucide', 'tabler', 'logos', 'simple-icons'].map((prefix) => {
    const json = JSON.parse(fs.readFileSync(require.resolve(`@iconify-json/${prefix}/icons.json`), 'utf-8'))
    return [prefix, Object.keys(json.icons).length]
  }))
  // 构建时间与不透明发布指纹只算一次,define 与 build-info.txt 共用（不暴露原始 Git Commit SHA）
  const buildTime = DateTime.now().setZone(env.VITE_BIZ_TIMEZONE || 'Asia/Shanghai').toFormat('yyyy-MM-dd HH:mm:ss')
  const rawBuildHash = process.env.VITE_BUILD_HASH || ''
  const publicBuildHash = rawBuildHash
    ? crypto.createHash('sha256').update(`${pkgVersion}|${buildTime}|${rawBuildHash}`).digest('hex').slice(0, 10)
    : 'N/A'

  const plugins = [
    ...(isProduction ? [privateSourceMapsPlugin({ release: process.env.VITE_BUILD_HASH || pkgVersion })] : []),
    iconifySubsetPlugin({ rootDir: process.cwd() }),
    canvasSandboxPlugin(),
    nodePolyfills({
      globals: {
        global: true,
        process: true,
        Buffer: true,
      },
    }),
    filterBuildPlugins(UnoCSS()),
    vue(),
    AutoImport({
      include: [/\.[tj]sx?$/, /\.vue$/, /\.vue\?vue/, /\.md$/],
      imports: ['vue', 'vue-router', 'pinia'],
      defaultExportByFilename: false,
      dirs: [],
      dts: isBuild ? false : './src/auto-imports.d.ts',
      // vueTemplate: false,
      eslintrc: {
        enabled: !isBuild,
        filepath: './.eslintrc-auto-import.json',
        globalsPropValue: true,
      },
    }),
    // Components({
    //   resolvers: [ElementPlusResolver()],
    // }),
    filterBuildPlugins(setupExtend({})),
    filterBuildPlugins(createSvgIconsPlugin({
      // 自定义 SVG 只放 src/shared/icons/(Logo/协议标识等字体覆盖不了的图);svg_icon/svg 是若依存量 sprite,这轮不迁
      iconDirs: [
        path.resolve(process.cwd(), 'src/shared/icons'),
        path.resolve(process.cwd(), 'src/admin/components/svg_icon/svg'),
      ],
      symbolId: 'icon-[dir]-[name]',
      svgoOptions: command === 'build',
      // customDomId: '__svg__icons__dom__',
    })),
    {
      name: 'log-build-info-dev',
      apply: 'serve',
      configureServer(server) {
        server.middlewares.use((req, res, next) => {
          if (req.url.split('?')[0] === '/build-info.txt') {
            res.setHeader('Content-Type', 'text/plain; charset=utf-8')
            res.end(`Version: ${pkgVersion}\nBuild Time: ${buildTime}\nBuild Hash: ${publicBuildHash}`)
          } else {
            next()
          }
        })
      },
    },
    {
      name: 'log-build-info',
      apply: 'build',
      generateBundle() {
        const fileName = 'build-info.txt'
        const fileContent = `Version: ${pkgVersion}\nBuild Time: ${buildTime}\nBuild Hash: ${publicBuildHash}`
        this.emitFile({ type: 'asset', fileName, source: fileContent })
        console.log(`Build completed at: ${buildTime} and release id ${publicBuildHash}`)
      },
    },
    {
      // dev 静态资源: /upload/* 由 vite 直接读共享磁盘目录, 对齐生产 nginx `location /upload/ { alias ...; }`
      // 不经任何后端,与后端切换解耦; 两后端共享同一上传目录, 切 Nest/Go 图片都正常
      name: 'dev-upload-static',
      apply: 'serve',
      configureServer(server) {
        server.middlewares.use((req, res, next) => {
          const u = (req.url || '').split('?')[0]
          if (!u.startsWith('/upload/')) return next()
          // 去掉 /upload/ 前缀映射到磁盘目录; decodeURIComponent 处理中文/空格文件名
          // 非法 % 编码(如 %E0/裸 %)会让 decodeURIComponent 抛 URIError, 兜住退回 next 不炸请求链
          let rel
          try {
            rel = decodeURIComponent(u.slice('/upload/'.length))
          } catch {
            return next()
          }
          // 防目录穿越: 用 path.relative 判断解析后路径是否真在 uploadDir 内
          // (不能用 startsWith 前缀比对, 会把 uploads_evil 这类同前缀兄弟目录误判为在内)
          const rootDir = path.resolve(uploadDir)
          const filePath = path.resolve(rootDir, rel)
          const relToRoot = path.relative(rootDir, filePath)
          if (relToRoot.startsWith('..') || path.isAbsolute(relToRoot)) return next()
          fs.stat(filePath, (err, stat) => {
            if (err || !stat.isFile()) return next()
            const ext = path.extname(filePath).toLowerCase()
            // 禁止在同源开发服务器内联执行 HTML/SVG/JS/XML 等活跃文档（与 Go 生产沙箱路由对齐）
            if (['.html', '.htm', '.xhtml', '.svg', '.svgz', '.js', '.mjs', '.xml'].includes(ext)) {
              res.statusCode = 403
              res.end('Forbidden')
              return
            }
            const inlineImageMime = {
              '.png': 'image/png', '.jpg': 'image/jpeg', '.jpeg': 'image/jpeg',
              '.gif': 'image/gif', '.webp': 'image/webp', '.bmp': 'image/bmp',
              '.ico': 'image/x-icon', '.avif': 'image/avif',
            }[ext]
            res.setHeader('X-Content-Type-Options', 'nosniff')
            res.setHeader('Content-Security-Policy', "default-src 'none'; sandbox")
            if (inlineImageMime) {
              res.setHeader('Content-Type', inlineImageMime)
            } else {
              res.setHeader('Content-Type', 'application/octet-stream')
              res.setHeader('Content-Disposition', 'attachment')
            }
            res.setHeader('Content-Length', stat.size)
            fs.createReadStream(filePath).pipe(res)
          })
        })
      },
    },
    {
      // dev 多入口 history fallback: /admin* -> admin.html, 其余 -> index.html
      name: 'mpa-dev-fallback',
      apply: 'serve',
      configureServer(server) {
        server.middlewares.use((req, res, next) => {
          const u = (req.url || '').split('?')[0]
          // 只对页面导航(Accept: text/html)做 history fallback; API 代理(/api-*),/upload 静态,源码,vite 内部请求一律放行
          if (!req.headers.accept || !req.headers.accept.includes('text/html')) return next()
          if (u.startsWith('/@') || u.startsWith('/src/') || u.startsWith('/node_modules/') || u.includes('.')) return next()
          req.url = /^\/admin(\/|$)/.test(u) ? '/admin.html' : '/index.html'
          next()
        })
      },
    },
  ]
  if (isBuild && VITE_BUILD_COMPRESS) {
    const compressList = VITE_BUILD_COMPRESS.split(',')
    if (compressList.includes('gzip')) {
      plugins.push(
        compression({
          ext: '.gz',
          // 跳过 .map(会被 privateSourceMapsPlugin 移出并删除),避免白压缩再删
          filter: /\.(js|mjs|json|css|html|svg)$/i,
          verbose: false,
          deleteOriginFile: false,
        }),
      )
    }
    if (compressList.includes('brotli')) {
      plugins.push(
        compression({
          ext: '.br',
          algorithm: 'brotliCompress',
          filter: /\.(js|mjs|json|css|html|svg)$/i,
          verbose: false,
          deleteOriginFile: false,
        }),
      )
    }
  }
  /** @type {import('vite').UserConfig} */
  const config = {
    build: {
      target: 'es2020',
      reportCompressedSize: false,
      chunkSizeWarningLimit: 5000, // 单位是 kB
      sourcemap: isProduction ? 'hidden' : true,
      rollupOptions: {
        // 多入口: admin.html(管理后台) + index.html(对外业务, 作根入口)
        input: {
          admin: fileURLToPath(new URL('./admin.html', import.meta.url)),
          client: fileURLToPath(new URL('./index.html', import.meta.url)),
        },
        output: {
          // DEC_20260725_095106 资产名去 .mjs 落成 .js:nginx <1.25 无 .mjs MIME 映射致 ESM 拒绝执行
          assetFileNames(info) {
            return info.names[0]?.endsWith('.mjs') ? 'assets/[name]-[hash].js' : 'assets/[name]-[hash][extname]'
          },
          codeSplitting: {
            groups: [
              { name: 'shared-runtime', priority: 10, test: (id) => id.includes('vite/preload-helper') || id.includes('vite-plugin-node-polyfills') },
              { name: 'echarts', priority: 1, test: (id) => id.includes('node_modules/echarts') },
            ],
          },
        },
      },
      commonjsOptions: {
        transformMixedEsModules: true,
      },
    },
    // 部署生产环境和开发环境下的URL.
    // 默认情况下,vite 会假设你的应用是被部署在一个域名的根路径上
    // 例如 https://www.ruoyi.vip/.如果应用被部署在一个子路径上,你就需要用这个选项指定这个子路径.例如,如果你的应用被部署在 https://www.ruoyi.vip/admin/,则设置 baseUrl 为 /admin/.
    base: VITE_APP_ENV === 'production' ? '/' : '/',
    // 把版本号 + 构建 hash + 构建时间注入运行时,供界面显示和版本检测对比 /build-info.txt
    define: {
      __ADMIN_ICON_COUNTS__: JSON.stringify(iconCounts),
      'import.meta.env.VITE_BUILD_HASH': JSON.stringify(publicBuildHash),
      'import.meta.env.VITE_APP_VERSION': JSON.stringify(pkgVersion),
      'import.meta.env.VITE_BUILD_TIME': JSON.stringify(buildTime),
    },
    plugins,
    // plugins: createVitePlugins(env, command === 'build'),
    // 本地 ESM 包随业务源码修改,不复用只按锁文件/配置失效的依赖预构建缓存.
    optimizeDeps: {
      exclude: ['@terax/frontend-observability', '@terax/frontend-observability/vue'],
      rolldownOptions: {
        transform: {
          define: {
            global: 'globalThis',
          },
        },
      },
    },
    resolve: {
      // https://cn.vitejs.dev/config/#resolve-alias
      alias: {
        // '~': path.resolve(__dirname, './'),
        '~': fileURLToPath(new URL('./', import.meta.url)),
        // '@': path.resolve(__dirname, './src')
        '@': fileURLToPath(new URL('./src', import.meta.url)),
        process: 'process/browser',
        crypto: 'crypto-browserify',
        stream: 'stream-browserify',
        zlib: 'browserify-zlib',
        util: 'rollup-plugin-node-polyfills/polyfills/util',
        sys: 'util',
        events: 'rollup-plugin-node-polyfills/polyfills/events',
        path: 'rollup-plugin-node-polyfills/polyfills/path',
        querystring: 'rollup-plugin-node-polyfills/polyfills/qs',
        url: 'rollup-plugin-node-polyfills/polyfills/url',
        http: 'rollup-plugin-node-polyfills/polyfills/http',
        https: 'rollup-plugin-node-polyfills/polyfills/http',
        os: 'rollup-plugin-node-polyfills/polyfills/os',
        assert: 'rollup-plugin-node-polyfills/polyfills/assert',
        constants: 'rollup-plugin-node-polyfills/polyfills/constants',
        _stream_duplex: 'rollup-plugin-node-polyfills/polyfills/readable-stream/duplex',
        _stream_passthrough: 'rollup-plugin-node-polyfills/polyfills/readable-stream/passthrough',
        _stream_readable: 'rollup-plugin-node-polyfills/polyfills/readable-stream/readable',
        _stream_writable: 'rollup-plugin-node-polyfills/polyfills/readable-stream/writable',
        _stream_transform: 'rollup-plugin-node-polyfills/polyfills/readable-stream/transform',
        timers: 'rollup-plugin-node-polyfills/polyfills/timers',
        console: 'rollup-plugin-node-polyfills/polyfills/console',
        vm: 'rollup-plugin-node-polyfills/polyfills/vm',
        tty: 'rollup-plugin-node-polyfills/polyfills/tty',
        domain: 'rollup-plugin-node-polyfills/polyfills/domain',
      },
      // https://cn.vitejs.dev/config/#resolve-extensions
      extensions: ['.mjs', '.js', '.ts', '.jsx', '.tsx', '.json', '.vue'],
    },
    // vite 相关配置（默认仅监听本机回环地址，防止局域网暴露开发服务与代理接口）
    server: {
      port: 5188,
      host: VITE_DEV_HOST || '127.0.0.1',
      open: false,
      proxy: {
        // 保留浏览器 Host，确保 Cookie CSRF 同源校验与前端可观测性同源校验在开发期一致生效
        '^/api(/|$)': {
          target: proxyGo,
          changeOrigin: false,
          ws: true,
        },
        '/ws': {
          target: proxyGo.replace(/^http/, 'ws'),
          changeOrigin: false,
          ws: true,
        },
      },
    },
    //fix:error:stdin>:7356:1: warning: "@charset" must be the first rule in the file
    css: {
      preprocessorOptions: {
        scss: {
          api: 'modern-compiler', // or 'modern'
          // But if you want to just silence deprecation warnings, use silenceDeprecations option:
          // silenceDeprecations: ['legacy-js-api'],
        },
      },
      // postcss: {
      //   plugins: [
      //     {
      //       postcssPlugin: 'internal:charset-removal',
      //       AtRule: {
      //         charset: (atRule) => {
      //           if (atRule.name === 'charset') {
      //             atRule.remove()
      //           }
      //         },
      //       },
      //     },
      //   ],
      // },
    },
  }

  // if (isProduction) {
  //   config.oxc = {
  //     drop: ['console', 'debugger'],
  //   }
  // }

  return config
})
