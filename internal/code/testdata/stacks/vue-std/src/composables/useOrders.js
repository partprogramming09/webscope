import ky from 'ky'

export function useOrders() {
  return ky.get('/api/orders/1')
}
