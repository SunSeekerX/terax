import { createRouter, createWebHistory } from 'vue-router'

const TeraxHome = () => import('./views/home.vue')

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', name: 'TeraxCatalog', component: TeraxHome, meta: { view: 'catalog', title: '全部硬件图谱' } },
    { path: '/catalog', redirect: '/' },
    { path: '/mods', name: 'TeraxMods', component: TeraxHome, meta: { view: 'catalog', moddedOnly: true, title: '魔改血统档案' } },
    { path: '/category/:category', name: 'TeraxCategory', component: TeraxHome, meta: { view: 'catalog', title: '品类硬件图谱' } },
    { path: '/leaderboard', name: 'TeraxLeaderboard', component: TeraxHome, meta: { view: 'leaderboard', title: '算力性价比天梯' } },
    { path: '/compare', name: 'TeraxCompare', component: TeraxHome, meta: { view: 'compare', title: '横向对比台' } },
    { path: '/ai-lab', name: 'TeraxAILab', component: TeraxHome, meta: { view: 'ai_lab', title: 'AI 算力实验室' } },
    { path: '/gaming', name: 'TeraxGaming', component: TeraxHome, meta: { view: 'gaming', title: '游戏帧率推演' } },
    { path: '/video-lab', name: 'TeraxVideoLab', component: TeraxHome, meta: { view: 'video_lab', title: '视频编解码矩阵' } },
    { path: '/pc-builder', name: 'TeraxPCBuilder', component: TeraxHome, meta: { view: 'pc_builder', title: '装机兼容 / 防烧' } },
    { path: '/verify', name: 'TeraxVerify', component: TeraxHome, meta: { view: 'verify', title: 'SN 验卡 / 矿潮' } },
    { path: '/settings', name: 'TeraxSettings', component: TeraxHome, meta: { view: 'settings', title: '外观与主题设置' } },
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
})

export default router
