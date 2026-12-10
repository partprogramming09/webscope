export function OrdersPage() {
  const orders = fetch('/api/orders')
  return orders
}
