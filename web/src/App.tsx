import { Route, Routes } from 'react-router'
import AppLayout from '@/components/layout/AppLayout'
import Overview from '@/pages/Overview'
import Providers from '@/pages/Providers'
import Tuning from '@/pages/Tuning'
import Backups from '@/pages/Backups'
import Logs from '@/pages/Logs'
import Settings from '@/pages/Settings'

export default function App() {
  return (
    <Routes>
      <Route element={<AppLayout />}>
        <Route path="/" element={<Overview />} />
        <Route path="/providers" element={<Providers />} />
        <Route path="/tuning" element={<Tuning />} />
        <Route path="/backups" element={<Backups />} />
        <Route path="/logs" element={<Logs />} />
        <Route path="/settings" element={<Settings />} />
      </Route>
    </Routes>
  )
}
