<template>
  <div class="inline-block">
    <div class="user-info-head" @click="editCropper">
      <img :src="options.img" title="点击上传头像" alt="用户头像" class="img-circle img-lg object-cover" />
    </div>
    <el-dialog
      :title="title"
      v-model="open"
      width="min(760px, calc(100vw - 24px))"
      align-center
      append-to-body
      :show-close="!uploading"
      :close-on-press-escape="!uploading"
      :close-on-click-modal="!uploading"
      @opened="modalOpened"
      @close="closeDialog"
    >
      <div class="grid grid-cols-1 md:grid-cols-2 gap-4 items-center">
        <!-- 裁剪区兼作拖拽区:拖入图片直接进裁剪器(复用 beforeUpload) -->
        <div
          class="relative h-[340px] w-full overflow-hidden rounded-lg border border-solid border-[var(--el-border-color-lighter)]"
          @dragenter="onDragEnter"
          @dragover="onDragOver"
          @dragleave="onDragLeave"
          @drop="onDrop"
        >
          <vue-cropper
            v-if="visible"
            ref="cropper"
            :img="options.img"
            :info="true"
            :autoCrop="options.autoCrop"
            :autoCropWidth="options.autoCropWidth"
            :autoCropHeight="options.autoCropHeight"
            :fixedBox="options.fixedBox"
            :outputType="options.outputType"
            @realTime="realTime"
          />
          <div
            v-if="dragging"
            class="absolute inset-0 z-10 flex items-center justify-center pointer-events-none border-2 border-dashed rounded-lg"
            style="border-color: var(--el-color-primary); background-color: var(--el-color-primary-light-9)"
          >
            <span class="font-medium text-[var(--el-color-primary)]">拖放图片到此处</span>
          </div>
        </div>
        <div class="flex h-[240px] md:h-[340px] items-center justify-center rounded-lg bg-[var(--el-fill-color-lighter)]">
          <div class="h-[200px] w-[200px] overflow-hidden rounded-full border border-solid border-[var(--el-border-color)] shadow-sm">
            <img :src="options.previews.url" :style="options.previews.img" alt="头像预览" />
          </div>
        </div>
      </div>
      <template #footer>
        <div class="flex w-full flex-wrap items-center gap-2 [&_.el-button+_.el-button]:!ml-0">
          <el-upload action="#" :http-request="requestUpload" :show-file-list="false" :before-upload="beforeUpload">
            <el-button icon="Upload" :disabled="uploading">选择图片</el-button>
          </el-upload>
          <el-button icon="Plus" :disabled="uploading" @click="changeScale(1)">放大</el-button>
          <el-button icon="Minus" :disabled="uploading" @click="changeScale(-1)">缩小</el-button>
          <el-button icon="RefreshLeft" :disabled="uploading" @click="rotateLeft">左旋</el-button>
          <el-button icon="RefreshRight" :disabled="uploading" @click="rotateRight">右旋</el-button>
          <el-button type="primary" class="ml-auto" :loading="uploading" @click="uploadImg">保存头像</el-button>
        </div>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import 'vue-cropper/dist/index.css'
import { VueCropper } from 'vue-cropper'

import { msgError, msgSuccess, uploadAvatar } from '@/admin/libs/index.js'
import { useUserStore } from '@/admin/store/index.js'
import { env } from '@/shared/libs/env.js'
import { useFileDrop } from '@/shared/libs/use_file_drop.js'

const userStore = useUserStore()
const cropper = useTemplateRef('cropper')

// 拖拽图片到裁剪区(取第一张,复用 beforeUpload 读入裁剪器)
const { dragging, onDragEnter, onDragOver, onDragLeave, onDrop } = useFileDrop((files) => beforeUpload(files[0]))

const open = ref(false)
const visible = ref(false)
const uploading = ref(false)
const title = ref('修改头像')

// 图片裁剪数据
const options = reactive({
  img: userStore.avatar,
  autoCrop: true,
  autoCropWidth: 200,
  autoCropHeight: 200,
  fixedBox: true,
  outputType: 'png',
  previews: {},
})

const editCropper = () => {
  options.img = userStore.avatar
  open.value = true
}

const modalOpened = () => {
  visible.value = true
}

const requestUpload = () => {}

const rotateLeft = () => {
  cropper.value?.rotateLeft()
}

const rotateRight = () => {
  cropper.value?.rotateRight()
}

const changeScale = (num) => {
  cropper.value?.changeScale(num || 1)
}

const beforeUpload = (file) => {
  if (!file || file.type.indexOf('image/') === -1) {
    msgError('文件格式错误，请上传图片类型，如 JPG、PNG 后缀的文件。')
    return false
  }
  const reader = new FileReader()
  reader.readAsDataURL(file)
  reader.onload = () => {
    options.img = reader.result
  }
  return false
}

const uploadImg = () => {
  if (uploading.value || !cropper.value) return
  uploading.value = true
  cropper.value.getCropBlob(async (data) => {
    try {
      const formData = new FormData()
      const ext = data.type?.split('/')[1] || 'png'
      formData.append('avatarfile', data, `avatar.${ext}`)
      const response = await uploadAvatar(formData)
      if (!response) return
      open.value = false
      options.img = env.uploadBase + response.data.imgUrl
      userStore.avatar = options.img
      msgSuccess('修改成功')
      visible.value = false
    } finally {
      uploading.value = false
    }
  })
}

const realTime = (data) => {
  options.previews = data
}

const closeDialog = () => {
  options.img = userStore.avatar
  options.previews = {}
  visible.value = false
}
</script>

<style lang="scss" scoped>
.user-info-head {
  display: inline-block;
  position: relative;
  height: 120px;
}

.user-info-head:hover::after {
  content: '+';
  position: absolute;
  border-radius: 50%;
  background: rgb(0 0 0 / 50%);
  color: #eee;
  font-size: 24px;
  text-align: center;
  line-height: 120px;
  cursor: pointer;
  inset: 0;
}
</style>
