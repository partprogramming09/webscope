<template>
  <div>Order</div>
</template>

<script setup>
const { data } = await useAsyncData(() => $fetch('/api/orders'))
</script>
