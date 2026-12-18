import { finishUpstreamResponse } from '../utils/upstreamAvailability'

export default defineNitroPlugin((nitroApp) => {
  nitroApp.hooks.hook('render:response', (response, { event }) => {
    finishUpstreamResponse(
      event,
      response,
      response.statusCode ?? getResponseStatus(event),
    )
  })
})
