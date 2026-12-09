// TeraX 全品类硬件品牌视觉映射库（官方品牌色 + 离线 simple-icons 矢量 Logo + 无 Logo 品牌高辨识双字徽章）
// 所有 simple-icons:* 字符串均由 scripts/iconify_subset_plugin.js 在构建期自动静态抽入离线精简子集（~20KB），零外网请求。

const BRAND_SPECS = [
  // 核心芯片 / GPU / CPU / SoC
  { match: /^nvidia/i, icon: 'simple-icons:nvidia', color: '#76B900', darkColor: '#8ED617', short: 'NV' },
  { match: /^(amd|ati\b)/i, icon: 'simple-icons:amd', color: '#E11D48', darkColor: '#FB7185', short: 'AMD' },
  { match: /^intel/i, icon: 'simple-icons:intel', color: '#0071C5', darkColor: '#38BDF8', short: 'IN' },
  { match: /^apple/i, icon: 'simple-icons:apple', color: '#334155', darkColor: '#E2E8F0', short: 'AP' },
  { match: /^qualcomm|snapdragon|高通/i, icon: 'simple-icons:qualcomm', color: '#DC2626', darkColor: '#F87171', short: 'QC' },
  { match: /^mediatek|联发科|天玑/i, icon: 'simple-icons:mediatek', color: '#D97706', darkColor: '#FBBF24', short: 'MTK' },
  { match: /^samsung|三星/i, icon: 'simple-icons:samsung', color: '#1D4ED8', darkColor: '#60A5FA', short: 'SS' },
  { match: /^huawei|hisilicon|华为|海思|麒麟/i, icon: 'simple-icons:huawei', color: '#DC2626', darkColor: '#F87171', short: 'HW' },
  { match: /^xiaomi|redmi|小米/i, icon: 'simple-icons:xiaomi', color: '#EA580C', darkColor: '#FB923C', short: 'MI' },
  { match: /^honor|荣耀/i, icon: 'simple-icons:honor', color: '#0284C7', darkColor: '#38BDF8', short: 'HN' },
  { match: /^oneplus|一加/i, icon: 'simple-icons:oneplus', color: '#DC2626', darkColor: '#F87171', short: '1+' },
  { match: /^oppo/i, icon: 'simple-icons:oppo', color: '#16A34A', darkColor: '#4ADE80', short: 'OP' },
  { match: /^vivo/i, icon: 'simple-icons:vivo', color: '#2563EB', darkColor: '#60A5FA', short: 'VV' },
  { match: /^google/i, icon: 'simple-icons:google', color: '#2563EB', darkColor: '#60A5FA', short: 'GG' },
  { match: /^motorola/i, icon: 'simple-icons:motorola', color: '#0284C7', darkColor: '#38BDF8', short: 'MO' },
  { match: /^arm\b/i, icon: 'simple-icons:arm', color: '#0284C7', darkColor: '#38BDF8', short: 'ARM' },
  { match: /^risc-?v/i, icon: 'simple-icons:riscv', color: '#D97706', darkColor: '#FBBF24', short: 'RV' },
  { match: /^ibm/i, icon: 'simple-icons:ibm', color: '#1D4ED8', darkColor: '#60A5FA', short: 'IBM' },
  { match: /^oracle|sun\b/i, icon: 'simple-icons:oracle', color: '#DC2626', darkColor: '#F87171', short: 'OR' },
  { match: /^fujitsu/i, icon: 'simple-icons:fujitsu', color: '#DC2626', darkColor: '#F87171', short: 'FJ' },
  { match: /^nec\b/i, icon: 'simple-icons:nec', color: '#1D4ED8', darkColor: '#60A5FA', short: 'NEC' },
  { match: /^hitachi/i, icon: 'simple-icons:hitachi', color: '#DC2626', darkColor: '#F87171', short: 'HT' },
  { match: /^broadcom/i, icon: 'simple-icons:broadcom', color: '#DC2626', darkColor: '#F87171', short: 'BC' },
  { match: /^nxp/i, icon: 'simple-icons:nxp', color: '#D97706', darkColor: '#FBBF24', short: 'NXP' },
  { match: /^stmicro/i, icon: 'simple-icons:stmicroelectronics', color: '#2563EB', darkColor: '#60A5FA', short: 'ST' },
  { match: /^raspberry/i, icon: 'simple-icons:raspberrypi', color: '#DB2777', darkColor: '#F472B6', short: 'RPi' },
  { match: /^espressif/i, icon: 'simple-icons:espressif', color: '#DC2626', darkColor: '#F87171', short: 'ESP' },
  { match: /^moore|摩尔线程/i, icon: '', color: '#EA580C', darkColor: '#FB923C', short: 'MT' },
  { match: /^loongson|龙芯/i, icon: '', color: '#DC2626', darkColor: '#F87171', short: 'LS' },
  { match: /^zhaoxin|兆芯/i, icon: '', color: '#2563EB', darkColor: '#60A5FA', short: 'ZX' },
  { match: /^hygon|海光/i, icon: '', color: '#0284C7', darkColor: '#38BDF8', short: 'HG' },
  { match: /^phytium|飞腾/i, icon: '', color: '#2563EB', darkColor: '#60A5FA', short: 'FT' },
  { match: /^via\b|cyrix/i, icon: '', color: '#0891B2', darkColor: '#22D3EE', short: 'VIA' },
  { match: /^rockchip|瑞芯微/i, icon: '', color: '#0284C7', darkColor: '#38BDF8', short: 'RK' },

  // 板卡 / 整机 / 笔电 / 掌机
  { match: /\brog\b|republic of gamers/i, icon: 'simple-icons:republicofgamers', color: '#E11D48', darkColor: '#FB7185', short: 'ROG' },
  { match: /^asus|华硕/i, icon: 'simple-icons:asus', color: '#0284C7', darkColor: '#38BDF8', short: 'AS' },
  { match: /^msi|微星/i, icon: 'simple-icons:msi', color: '#DC2626', darkColor: '#F87171', short: 'MSI' },
  { match: /^gigabyte|aorus|技嘉/i, icon: '', color: '#EA580C', darkColor: '#FB923C', short: 'GB' },
  { match: /^asrock|华擎/i, icon: '', color: '#16A34A', darkColor: '#4ADE80', short: 'AR' },
  { match: /^evga/i, icon: '', color: '#475569', darkColor: '#CBD5E1', short: 'EV' },
  { match: /^sapphire|蓝宝石/i, icon: '', color: '#0284C7', darkColor: '#38BDF8', short: 'SP' },
  { match: /^zotac|索泰/i, icon: '', color: '#D97706', darkColor: '#FBBF24', short: 'ZT' },
  { match: /^colorful|igame|七彩虹/i, icon: '', color: '#E11D48', darkColor: '#FB7185', short: 'CF' },
  { match: /^powercolor|撼讯/i, icon: '', color: '#DC2626', darkColor: '#F87171', short: 'PC' },
  { match: /^xfx|讯景/i, icon: '', color: '#0284C7', darkColor: '#38BDF8', short: 'XFX' },
  { match: /^galax|影驰/i, icon: '', color: '#0891B2', darkColor: '#22D3EE', short: 'GX' },
  { match: /^palit|gainward|耕升/i, icon: '', color: '#DC2626', darkColor: '#F87171', short: 'PL' },
  { match: /^inno3d|映众/i, icon: '', color: '#EA580C', darkColor: '#FB923C', short: 'IN3' },
  { match: /^pny/i, icon: '', color: '#2563EB', darkColor: '#60A5FA', short: 'PNY' },
  { match: /^biostar|映泰/i, icon: '', color: '#D97706', darkColor: '#FBBF24', short: 'BS' },
  { match: /^supermicro|超微/i, icon: 'simple-icons:supermicro', color: '#0284C7', darkColor: '#38BDF8', short: 'SM' },
  { match: /^dell|alienware|戴尔/i, icon: 'simple-icons:dell', color: '#0284C7', darkColor: '#38BDF8', short: 'DL' },
  { match: /^hp\b|hewlett|惠普/i, icon: 'simple-icons:hp', color: '#0284C7', darkColor: '#38BDF8', short: 'HP' },
  { match: /^lenovo|thinkpad|联想/i, icon: 'simple-icons:lenovo', color: '#DC2626', darkColor: '#F87171', short: 'LN' },
  { match: /^acer|predator|宏碁/i, icon: 'simple-icons:acer', color: '#65A30D', darkColor: '#A3E635', short: 'AC' },
  { match: /^razer|雷蛇/i, icon: 'simple-icons:razer', color: '#16A34A', darkColor: '#4ADE80', short: 'RZ' },
  { match: /^valve|steam/i, icon: 'simple-icons:valve', color: '#2563EB', darkColor: '#60A5FA', short: 'VL' },
  { match: /^nintendo|任天堂/i, icon: 'simple-icons:nintendo', color: '#DC2626', darkColor: '#F87171', short: 'NT' },
  { match: /^playstation/i, icon: 'simple-icons:playstation', color: '#2563EB', darkColor: '#60A5FA', short: 'PS' },
  { match: /^xbox/i, icon: 'simple-icons:xbox', color: '#16A34A', darkColor: '#4ADE80', short: 'XB' },

  // 内存 / 存储
  { match: /^corsair|海盗船/i, icon: 'simple-icons:corsair', color: '#CA8A04', darkColor: '#FACC15', short: 'CS' },
  { match: /^kingston|fury|金士顿/i, icon: 'simple-icons:kingstontechnology', color: '#DC2626', darkColor: '#F87171', short: 'KS' },
  { match: /^g\.?skill|芝奇/i, icon: '', color: '#E11D48', darkColor: '#FB7185', short: 'GS' },
  { match: /^team\s?group|十铨/i, icon: '', color: '#EA580C', darkColor: '#FB923C', short: 'TG' },
  { match: /^crucial|micron|英睿达|美光/i, icon: '', color: '#2563EB', darkColor: '#60A5FA', short: 'CR' },
  { match: /^sk\s?hynix|hynix|海力士/i, icon: '', color: '#EA580C', darkColor: '#FB923C', short: 'SK' },
  { match: /^kioxia|铠侠/i, icon: '', color: '#DB2777', darkColor: '#F472B6', short: 'KX' },
  { match: /^western\s?digital|^wd\b|西数/i, icon: 'simple-icons:westerndigital', color: '#2563EB', darkColor: '#60A5FA', short: 'WD' },
  { match: /^sandisk|闪迪/i, icon: 'simple-icons:sandisk', color: '#DC2626', darkColor: '#F87171', short: 'SD' },
  { match: /^seagate|希捷/i, icon: 'simple-icons:seagate', color: '#16A34A', darkColor: '#4ADE80', short: 'SG' },
  { match: /^toshiba|东芝/i, icon: 'simple-icons:toshiba', color: '#DC2626', darkColor: '#F87171', short: 'TS' },
  { match: /^adata|xpg|威刚/i, icon: '', color: '#0284C7', darkColor: '#38BDF8', short: 'AD' },
  { match: /^patriot|博帝/i, icon: '', color: '#DC2626', darkColor: '#F87171', short: 'PT' },
  { match: /^lexar|雷克沙/i, icon: '', color: '#475569', darkColor: '#CBD5E1', short: 'LX' },
  { match: /^silicon\s?power/i, icon: '', color: '#0891B2', darkColor: '#22D3EE', short: 'SP' },
  { match: /^geil|金邦/i, icon: '', color: '#D97706', darkColor: '#FBBF24', short: 'GL' },
  { match: /^mushkin/i, icon: '', color: '#16A34A', darkColor: '#4ADE80', short: 'MK' },
  { match: /^klevv|科赋/i, icon: '', color: '#0284C7', darkColor: '#38BDF8', short: 'KV' },
  { match: /^oloy/i, icon: '', color: '#7C3AED', darkColor: '#C084FC', short: 'OL' },
  { match: /^solidigm/i, icon: '', color: '#7C3AED', darkColor: '#C084FC', short: 'SL' },
  { match: /^ymtc|zhitai|致态|长江存储/i, icon: '', color: '#2563EB', darkColor: '#60A5FA', short: 'ZT' },

  // 机电散 / 电源 / 散热 / 机箱
  { match: /^cooler\s?master|酷冷/i, icon: 'simple-icons:coolermaster', color: '#7C3AED', darkColor: '#C084FC', short: 'CM' },
  { match: /^deepcool|九州风神/i, icon: 'simple-icons:deepcool', color: '#0D9488', darkColor: '#2DD4BF', short: 'DC' },
  { match: /^nzxt|恩杰/i, icon: 'simple-icons:nzxt', color: '#7C3AED', darkColor: '#C084FC', short: 'NZ' },
  { match: /^noctua|猫头鹰/i, icon: '', color: '#B45309', darkColor: '#F59E0B', short: 'NO' },
  { match: /^thermalright|利民/i, icon: '', color: '#EA580C', darkColor: '#FB923C', short: 'TR' },
  { match: /^thermaltake|曜越/i, icon: '', color: '#DC2626', darkColor: '#F87171', short: 'TT' },
  { match: /^be\s?quiet/i, icon: '', color: '#EA580C', darkColor: '#FB923C', short: 'BQ' },
  { match: /^lian\s?li|联力/i, icon: '', color: '#475569', darkColor: '#CBD5E1', short: 'LL' },
  { match: /^fractal/i, icon: '', color: '#2563EB', darkColor: '#60A5FA', short: 'FD' },
  { match: /^phanteks|追风者/i, icon: '', color: '#0891B2', darkColor: '#22D3EE', short: 'PH' },
  { match: /^seasonic|海韵/i, icon: '', color: '#D97706', darkColor: '#FBBF24', short: 'SS' },
  { match: /^super\s?flower|振华/i, icon: '', color: '#0284C7', darkColor: '#38BDF8', short: 'SF' },
  { match: /^fsp|全汉/i, icon: '', color: '#0284C7', darkColor: '#38BDF8', short: 'FSP' },
  { match: /^silverstone|银欣/i, icon: '', color: '#475569', darkColor: '#CBD5E1', short: 'SV' },
  { match: /^antec|安钛克/i, icon: '', color: '#CA8A04', darkColor: '#FACC15', short: 'AT' },
  { match: /^enermax|安耐美/i, icon: '', color: '#DC2626', darkColor: '#F87171', short: 'EN' },
  { match: /^arctic/i, icon: '', color: '#0284C7', darkColor: '#38BDF8', short: 'AR' },
  { match: /^id-?cooling/i, icon: '', color: '#EA580C', darkColor: '#FB923C', short: 'ID' },
  { match: /^cougar|骨伽/i, icon: '', color: '#EA580C', darkColor: '#FB923C', short: 'CG' },
  { match: /^jonsbo|乔思伯/i, icon: '', color: '#0891B2', darkColor: '#22D3EE', short: 'JB' },
  { match: /^zalman|思民/i, icon: '', color: '#2563EB', darkColor: '#60A5FA', short: 'ZM' },
  { match: /^aerocool/i, icon: '', color: '#0284C7', darkColor: '#38BDF8', short: 'AE' },
  { match: /^honeywell|霍尼韦尔/i, icon: '', color: '#DC2626', darkColor: '#F87171', short: 'HW' },

  // 显示器 / 视听 / 网络扩展
  { match: /^lg\b/i, icon: 'simple-icons:lg', color: '#DB2777', darkColor: '#F472B6', short: 'LG' },
  { match: /^sony|索尼/i, icon: 'simple-icons:sony', color: '#334155', darkColor: '#E2E8F0', short: 'SN' },
  { match: /^sharp|夏普/i, icon: 'simple-icons:sharp', color: '#DC2626', darkColor: '#F87171', short: 'SH' },
  { match: /^panasonic|松下/i, icon: 'simple-icons:panasonic', color: '#1D4ED8', darkColor: '#60A5FA', short: 'PN' },
  { match: /^aoc\b/i, icon: '', color: '#DC2626', darkColor: '#F87171', short: 'AOC' },
  { match: /^benq|明基/i, icon: '', color: '#7C3AED', darkColor: '#C084FC', short: 'BQ' },
  { match: /^viewsonic|优派/i, icon: '', color: '#E11D48', darkColor: '#FB7185', short: 'VS' },
  { match: /^philips|飞利浦/i, icon: '', color: '#0284C7', darkColor: '#38BDF8', short: 'PH' },
  { match: /^eizo|艺卓/i, icon: '', color: '#0891B2', darkColor: '#22D3EE', short: 'EZ' },
  { match: /^logitech|罗技/i, icon: 'simple-icons:logitech', color: '#0891B2', darkColor: '#22D3EE', short: 'LG' },
  { match: /^steelseries|赛睿/i, icon: 'simple-icons:steelseries', color: '#EA580C', darkColor: '#FB923C', short: 'SS' },
  { match: /^elgato/i, icon: 'simple-icons:elgato', color: '#2563EB', darkColor: '#60A5FA', short: 'EL' },
  { match: /^blackmagic/i, icon: 'simple-icons:blackmagicdesign', color: '#D97706', darkColor: '#FBBF24', short: 'BM' },
  { match: /^cisco/i, icon: 'simple-icons:cisco', color: '#0284C7', darkColor: '#38BDF8', short: 'CS' },
  { match: /^tp-?link/i, icon: 'simple-icons:tplink', color: '#0D9488', darkColor: '#2DD4BF', short: 'TP' },
  { match: /^netgear/i, icon: 'simple-icons:netgear', color: '#7C3AED', darkColor: '#C084FC', short: 'NG' },
  { match: /^ubiquiti/i, icon: 'simple-icons:ubiquiti', color: '#2563EB', darkColor: '#60A5FA', short: 'UI' },
  { match: /^mikrotik/i, icon: 'simple-icons:mikrotik', color: '#475569', darkColor: '#CBD5E1', short: 'MT' },
  { match: /^synology|群晖/i, icon: 'simple-icons:synology', color: '#475569', darkColor: '#CBD5E1', short: 'SY' },
  { match: /^qnap|威联通/i, icon: 'simple-icons:qnap', color: '#0284C7', darkColor: '#38BDF8', short: 'QN' },
]

const FALLBACK_PALETTE = [
  { color: '#2563EB', darkColor: '#60A5FA' },
  { color: '#0891B2', darkColor: '#22D3EE' },
  { color: '#7C3AED', darkColor: '#C084FC' },
  { color: '#0D9488', darkColor: '#2DD4BF' },
  { color: '#D97706', darkColor: '#FBBF24' },
  { color: '#DB2777', darkColor: '#F472B6' },
  { color: '#16A34A', darkColor: '#4ADE80' },
  { color: '#EA580C', darkColor: '#FB923C' },
]

const metaCache = new Map()

function hashBrand(name) {
  let h = 0
  for (let i = 0; i < name.length; i++) h = (h * 31 + name.charCodeAt(i)) | 0
  return Math.abs(h)
}

function makeShortMonogram(name) {
  const clean = String(name || '').trim()
  if (!clean) return '?'
  const words = clean.split(/[\s\-_/]+/).filter(Boolean)
  if (words.length >= 2 && /^[A-Za-z0-9]/.test(words[0]) && /^[A-Za-z0-9]/.test(words[1])) {
    return (words[0][0] + words[1][0]).toUpperCase()
  }
  const ascii = clean.replace(/[^A-Za-z0-9]/g, '')
  if (ascii.length >= 2) return ascii.slice(0, 2).toUpperCase()
  return clean.slice(0, 2).toUpperCase()
}

export function resolveBrandMeta(brand) {
  const key = String(brand || '').trim()
  if (!key) {
    return { name: '--', icon: '', color: '#64748B', darkColor: '#94A3B8', short: '--' }
  }
  const cached = metaCache.get(key)
  if (cached) return cached

  let found = null
  for (const spec of BRAND_SPECS) {
    if (spec.match.test(key)) {
      found = {
        name: key,
        icon: spec.icon,
        color: spec.color,
        darkColor: spec.darkColor,
        short: spec.short,
      }
      break
    }
  }
  if (!found) {
    const pal = FALLBACK_PALETTE[hashBrand(key.toLowerCase()) % FALLBACK_PALETTE.length]
    found = {
      name: key,
      icon: '',
      color: pal.color,
      darkColor: pal.darkColor,
      short: makeShortMonogram(key),
    }
  }
  metaCache.set(key, found)
  return found
}
