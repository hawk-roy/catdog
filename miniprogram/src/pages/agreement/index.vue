<template>
  <web-view v-if="userAgreementUrl" :src="userAgreementUrl" />
</template>

<script setup>
import { userAgreementUrl } from '../../config'
</script>
