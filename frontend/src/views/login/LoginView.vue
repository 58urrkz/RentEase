<script setup lang="ts">
import { ref } from "vue";
import Recovery from "../../components/Recovery.vue";
import { busy, platform } from "../../data";
const register = ref(false);
function mode(next: "login" | "invite" | "register") {
  register.value = next === "register";
  activate.value = next === "invite";
  credentials.value = {
    ...blankCredentials(),
    Name: credentials.value.Name,
    Channel:
      new URLSearchParams(location.search).get("ref")?.slice(0, 32) || "",
  };
}
import {
  blankCredentials,
  credentials,
  activate,
  login,
} from "../../stores/workspace";
if (platform && new URLSearchParams(location.search).get("signup") === "1")
  mode("register");
</script>
<template>
  <div class="center">
    <div class="login">
      <form style="display: grid; gap: 14px" @submit.prevent="login(register)">
        <img src="/mark.svg" width="54" />
        <a v-if="platform" href="/">返回首页</a>
        <h1>租易居</h1>
        <p v-if="platform">
          {{
            register
              ? "创建独立账本，开始管理房源"
              : activate
                ? "已有账号请使用原密码，新成员请设置密码"
                : "登录房东工作台"
          }}
        </p>
        <p v-else>
          {{
            activate ? "使用家庭邀请码或首次初始化码" : "登录你的家庭房产工作台"
          }}
        </p>
        <label v-if="register"
          >组织名称<input
            v-model.trim="credentials.Organization"
            required
            maxlength="40"
            placeholder="例如 云栖公寓"
        /></label>
        <label
          >账号<input
            v-model.trim="credentials.Name"
            autocomplete="username"
            required
            :placeholder="platform ? '请输入账号' : '家庭成员账号'"
        /></label>
        <label
          >密码<input
            type="password"
            v-model="credentials.Password"
            required
            :autocomplete="
              activate || register ? 'new-password' : 'current-password'
            "
            :placeholder="register ? '至少 10 字节' : '请输入密码'"
        /></label>
        <label v-if="activate"
          >{{ platform ? "组织邀请码" : "邀请码 / 初始化码"
          }}<input v-model.trim="credentials.Code" required
        /></label>
        <button class="primary" :disabled="busy">
          {{ register ? "创建组织" : activate ? "激活并登录" : "登录" }}
        </button>
        <div class="actions" v-if="platform">
          <button
            type="button"
            v-if="register || activate"
            @click="mode('login')"
          >
            返回登录
          </button>
          <template v-else>
            <button type="button" @click="mode('register')">房东注册</button>
            <button type="button" @click="mode('invite')">加入组织</button>
          </template>
        </div>
        <button
          v-else
          type="button"
          @click="
            activate = !activate;
            credentials.Code = '';
          "
        >
          {{ activate ? "返回登录" : "首次使用 · 激活账号" }}
        </button>
      </form>
      <Recovery v-if="platform && !register && !activate" />
    </div>
  </div>
</template>
