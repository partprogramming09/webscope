<template>
  <div>Orders</div>
</template>

<script setup>
import http from '../api/http'

http.post('/orders', {})
</script>
