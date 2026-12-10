import { Route, Routes } from 'react-router-dom'

export function App() {
  return (
    <Routes>
      <Route path="/clients" element={<ClientsPage />} />
    </Routes>
  )
}
