import { computed, unref } from 'vue'
import { useRoute, useRouter } from 'vue-router'

export const useRouteTab = ({ base, param, names, fallback }) => {
  const route = useRoute(), router = useRouter()
  return computed({
    get: () => unref(names).includes(route.params[param]) ? route.params[param] : unref(fallback),
    set: value => {
      if (unref(names).includes(value) && value !== route.params[param]) {
        void router.push({ path: `${unref(base)}/${value}`, query: route.query, hash: route.hash })
      }
    },
  })
}
