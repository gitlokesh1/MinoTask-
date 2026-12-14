import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

// Panel gupt raaste ke neeche serve hota hai, isliye base './' —
// asset raaste relative rehte hain aur panel kisi bhi raaste par
// khul jaata hai. Raasta code me kahin hardcode nahi hai; panel
// apna raasta URL ke pehle hisse se khud pehchanta hai (api.ts).
export default defineConfig({
  plugins: [react()],
  base: './',
  server: {
    port: 5174,
    proxy: {
      '/api': 'http://localhost:8080',
    },
  },
});
