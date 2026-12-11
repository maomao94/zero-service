package dispatch

import "zero-service/app/podengine/podengine"

// Podman 网关方法。
const (
	MethodPodCreate    = "pod.create"
	MethodPodList      = "pod.list"
	MethodPodGet       = "pod.get"
	MethodPodStats     = "pod.stats"
	MethodPodLogs      = "pod.logs"
	MethodPodStart     = "pod.start"
	MethodPodStop      = "pod.stop"
	MethodPodRestart   = "pod.restart"
	MethodPodPause     = "pod.pause"
	MethodPodUnpause   = "pod.unpause"
	MethodPodDelete    = "pod.delete"
	MethodPodListNodes = "pod.listNodes"
	MethodImageList    = "image.list"
	MethodImagePull    = "image.pull"
	MethodImageRemove  = "image.remove"
)

func podmanRoutes(client podengine.PodEngineClient) map[string]Handler {
	return map[string]Handler{
		MethodPodCreate:    relay(client.CreatePod),
		MethodPodList:      relay(client.ListPods),
		MethodPodGet:       relay(client.GetPod),
		MethodPodStats:     relay(client.GetPodStats),
		MethodPodLogs:      relay(client.GetPodLogs),
		MethodPodStart:     relay(client.StartPod),
		MethodPodStop:      relay(client.StopPod),
		MethodPodRestart:   relay(client.RestartPod),
		MethodPodPause:     relay(client.PausePod),
		MethodPodUnpause:   relay(client.UnpausePod),
		MethodPodDelete:    relay(client.DeletePod),
		MethodPodListNodes: relay(client.ListNodes),
		MethodImageList:    relay(client.ListImages),
		MethodImagePull:    relay(client.PullImage),
		MethodImageRemove:  relay(client.RemoveImage),
	}
}
