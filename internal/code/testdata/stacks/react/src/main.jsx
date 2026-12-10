import { createBrowserRouter } from 'react-router-dom'

const router = createBrowserRouter([
  { path: '/orders', element: <OrdersPage /> },
  { path: '/orders/:id', element: <OrderPage /> },
])

export default router
