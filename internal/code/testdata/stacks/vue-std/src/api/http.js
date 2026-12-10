import axios from 'axios'

const http = axios.create({ baseURL: '/api' })

http.get('/api/health')

export default http
