<template>
  <div class="main">
    <router-link to="/"><img class="ico" src="/static/img/bookmarkLogo.png" /></router-link>
    <div class="main-body">
      <router-view />
    </div>
  </div>
</template>

<script>
export default {
  name: "Public",
  async created() {},
};
</script>

<style lang="less" scoped>
@import (reference) "../../assets/global.less";
.main {
  width: 100%;
  min-height: 100vh;
  flex-direction: column;
  gap: 0.12rem;
  padding: 0.12rem 0;
  display: flex;
  justify-content: center;
  align-items: center;

  .ico {
    display: block;
    width: min(2rem, 52vw);
  }
  @media screen and (max-width: 499px) {
    .main-body {
      min-width: 100%;
    }
  }

  @media screen and (min-width: 500px) {
    .main-body {
      min-width: 5rem;
    }
  }

  .main-body {
    max-width: 100%;
    overflow-wrap: anywhere;
    background-color: @publicBgColor;
    border-radius: 5px;
    padding: 0.1rem;
  }
}
</style>
