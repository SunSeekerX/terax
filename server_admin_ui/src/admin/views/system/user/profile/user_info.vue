<template>
  <el-form ref="userRef" :model="user" :rules="rules" label-position="top">
    <div class="admin-form-grid">
      <el-form-item label="用户昵称" prop="nickName">
        <el-input v-model="user.nickName" maxlength="30" placeholder="请输入用户昵称" />
      </el-form-item>
      <el-form-item label="手机号码" prop="phonenumber">
        <el-input v-model="user.phonenumber" maxlength="11" placeholder="请输入手机号码" />
      </el-form-item>
      <el-form-item label="邮箱" prop="email">
        <el-input v-model="user.email" maxlength="50" placeholder="请输入邮箱地址" />
      </el-form-item>
      <el-form-item label="性别">
        <el-radio-group v-model="user.sex">
          <el-radio value="0">男</el-radio>
          <el-radio value="1">女</el-radio>
        </el-radio-group>
      </el-form-item>
      <el-form-item class="admin-form-span-2 !mb-0">
        <div class="flex flex-wrap items-center gap-2 [&_.el-button+_.el-button]:!ml-0">
          <el-button type="primary" :loading="saving" @click="submit">保存资料</el-button>
          <el-button :disabled="saving" @click="close">关闭</el-button>
        </div>
      </el-form-item>
    </div>
  </el-form>
</template>

<script setup>
import { closePage, msgSuccess, updateUserProfile } from '@/admin/libs/index.js'

const props = defineProps({
  user: {
    type: Object,
  },
})

const userRef = useTemplateRef('userRef')
const saving = ref(false)

const rules = ref({
  nickName: [{ required: true, message: '用户昵称不能为空', trigger: 'blur' }],
  email: [
    { required: true, message: '邮箱地址不能为空', trigger: 'blur' },
    { type: 'email', message: '请输入正确的邮箱地址', trigger: ['blur', 'change'] },
  ],
  phonenumber: [
    { required: true, message: '手机号码不能为空', trigger: 'blur' },
    { pattern: /^1[3|4|5|6|7|8|9][0-9]\d{8}$/, message: '请输入正确的手机号码', trigger: 'blur' },
  ],
})

const submit = () => {
  if (saving.value) return
  userRef.value.validate(async (valid) => {
    if (!valid) return
    saving.value = true
    try {
      const response = await updateUserProfile(props.user)
      if (!response) return
      msgSuccess('修改成功')
    } finally {
      saving.value = false
    }
  })
}

const close = () => {
  closePage()
}
</script>
