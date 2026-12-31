import { useUI } from '@/stores/ui'

export function useMascotArt(): boolean {
  return useUI((s) => s.mascotArt)
}
