/*
Copyright 2024 FerretDB Operator

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controllers

import (
	"context"
	"fmt"
	"reflect"
	"time"

	"github.com/go-logr/logr"
	appsv1 "k8s.io/api/apps/v1"
	autoscalingv1 "k8s.io/api/autoscaling/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/tools/record"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/controller-runtime/pkg/source"

	ferretdbiov1alpha1 "github.com/ferretdb/ferretdb-operator/api/v1alpha1"
)

const (
	// ControllerName is the name of the FerretDB controller.
	ControllerName = "ferretdb-controller"

	// FinalizerName is the FerretDB finalizer.
	FinalizerName = "ferretdb.io/finalizer"

	// DefaultImage is the default FerretDB image.
	DefaultImage = "ghcr.io/ferretdb/ferretdb:latest"

	// DefaultPort is the default MongoDB protocol port.
	DefaultPort int32 = 27017

	// DefaultDebugPort is the default debug/metrics port.
	DefaultDebugPort int32 = 8088

	// DefaultHandler is the default backend handler.
	DefaultHandler = "pg"

	// DefaultAuth is the default authentication setting.
	DefaultAuth = true

	// DefaultLogLevel is the default log level.
	DefaultLogLevel = "info"

	// DefaultTelemetry is the default telemetry setting.
	DefaultTelemetry = "undecided"

	// serviceNameLabel is the label key for service name.
	serviceNameLabel = "ferretdb.io/service"

	// componentLabel is the label key for component.
	componentLabel = "ferretdb.io/component"
)

// FerretDBReconciler reconciles a FerretDB object.
type FerretDBReconciler struct {
	client.Client
	Log      logr.Logger
	Scheme   *runtime.Scheme
	Recorder record.EventRecorder
}

// +kubebuilder:rbac:groups=ferretdb.io,resources=ferretdbs,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=ferretdb.io,resources=ferretdbs/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=ferretdb.io,resources=ferretdbs/finalizers,verbs=update
// +kubebuilder:rbac:groups=apps,resources=deployments,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=apps,resources=statefulsets,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=core,resources=pods,verbs=get;list;watch
// +kubebuilder:rbac:groups=core,resources=services,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=core,resources=configmaps,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=core,resources=secrets,verbs=get;list;watch
// +kubebuilder:rbac:groups=networking.k8s.io,resources=ingresses,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=autoscaling,resources=horizontalpodautoscalers,verbs=get;list;watch;create;update;patch;delete

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the cluster closer to the desired state.
func (r *FerretDBReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := r.Log.WithValues("ferretdb", req.NamespacedName)

	// Fetch the FerretDB instance
	ferretdb := &ferretdbiov1alpha1.FerretDB{}
	err := r.Get(ctx, req.NamespacedName, ferretdb)
	if err != nil {
		if apierrors.IsNotFound(err) {
			logger.Info("FerretDB resource not found. Ignoring since object must be deleted.")
			return ctrl.Result{}, nil
		}
		logger.Error(err, "Failed to get FerretDB resource.")
		return ctrl.Result{}, err
	}

	// Check if the instance is marked for deletion
	if ferretdb.GetDeletionTimestamp() != nil {
		return r.handleDeletion(ctx, ferretdb, logger)
	}

	// Ensure finalizer is set
	if !controllerutil.ContainsFinalizer(ferretdb, FinalizerName) {
		controllerutil.AddFinalizer(ferretdb, FinalizerName)
		if err := r.Update(ctx, ferretdb); err != nil {
			logger.Error(err, "Failed to update FerretDB with finalizer.")
			return ctrl.Result{}, err
		}
	}

	// Set defaults
	r.setDefaults(ferretdb)

	// Reconcile the FerretDB instance
	result, err := r.reconcile(ctx, ferretdb, logger)
	if err != nil {
		logger.Error(err, "Reconciliation failed.")
		r.Recorder.Eventf(ferretdb, corev1.EventTypeWarning, "ReconcileError",
			"Failed to reconcile FerretDB: %v", err)
	}

	return result, err
}

// setDefaults sets default values for the FerretDB spec.
func (r *FerretDBReconciler) setDefaults(ferretdb *ferretdbiov1alpha1.FerretDB) {
	if ferretdb.Spec.Image == "" {
		ferretdb.Spec.Image = DefaultImage
	}
	if ferretdb.Spec.Replicas == 0 {
		ferretdb.Spec.Replicas = 1
	}
	if ferretdb.Spec.Port == 0 {
		ferretdb.Spec.Port = DefaultPort
	}
	if ferretdb.Spec.DebugPort == 0 {
		ferretdb.Spec.DebugPort = DefaultDebugPort
	}
	if ferretdb.Spec.Handler == "" {
		ferretdb.Spec.Handler = DefaultHandler
	}
	if ferretdb.Spec.LogLevel == "" {
		ferretdb.Spec.LogLevel = DefaultLogLevel
	}
	if ferretdb.Spec.Telemetry == "" {
		ferretdb.Spec.Telemetry = DefaultTelemetry
	}
}

// reconcile performs the main reconciliation logic.
func (r *FerretDBReconciler) reconcile(ctx context.Context, ferretdb *ferretdbiov1alpha1.FerretDB, logger logr.Logger) (ctrl.Result, error) {
	logger.Info("Starting FerretDB reconciliation.")

	// Update status to indicate we're reconciling
	ferretdb.Status.Replicas = ferretdb.Spec.Replicas
	ferretdb.SetCondition(ferretdbiov1alpha1.ConditionReady, metav1.ConditionFalse,
		ferretdbiov1alpha1.ReasonReconciling, "Reconciling FerretDB resource")

	// Create or update the ConfigMap
	if err := r.reconcileConfigMap(ctx, ferretdb, logger); err != nil {
		return ctrl.Result{}, err
	}

	// Create or update the Service
	service, err := r.reconcileService(ctx, ferretdb, logger)
	if err != nil {
		return ctrl.Result{}, err
	}

	// Create or update the Deployment
	deployment, err := r.reconcileDeployment(ctx, ferretdb, logger)
	if err != nil {
		return ctrl.Result{}, err
	}

	// Update status based on deployment
	if err := r.updateStatus(ctx, ferretdb, deployment, service, logger); err != nil {
		return ctrl.Result{}, err
	}

	logger.Info("FerretDB reconciliation completed successfully.")
	return ctrl.Result{}, nil
}

// reconcileConfigMap creates or updates the ConfigMap for FerretDB configuration.
func (r *FerretDBReconciler) reconcileConfigMap(ctx context.Context, ferretdb *ferretdbiov1alpha1.FerretDB, logger logr.Logger) error {
	configMapName := ferretdb.Name

	desiredConfigMap := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      configMapName,
			Namespace: ferretdb.Namespace,
			Labels:    r.getLabels(ferretdb),
		},
		Data: map[string]string{
			"FERRETDB_HANDLER":   ferretdb.Spec.Handler,
			"FERRETDB_LOG_LEVEL": ferretdb.Spec.LogLevel,
			"FERRETDB_TELEMETRY": ferretdb.Spec.Telemetry,
		},
	}

	// Set the owner reference
	if err := controllerutil.SetControllerReference(ferretdb, desiredConfigMap, r.Scheme); err != nil {
		logger.Error(err, "Failed to set owner reference on ConfigMap.")
		return err
	}

	// Check if ConfigMap already exists
	existingConfigMap := &corev1.ConfigMap{}
	err := r.Get(ctx, types.NamespacedName{Name: configMapName, Namespace: ferretdb.Namespace}, existingConfigMap)
	if err != nil && apierrors.IsNotFound(err) {
		// Create new ConfigMap
		logger.Info("Creating new ConfigMap.", "ConfigMap", configMapName)
		if err := r.Create(ctx, desiredConfigMap); err != nil {
			logger.Error(err, "Failed to create ConfigMap.")
			return err
		}
	} else if err != nil {
		logger.Error(err, "Failed to get ConfigMap.")
		return err
	} else {
		// Update existing ConfigMap if needed
		if !reflect.DeepEqual(existingConfigMap.Data, desiredConfigMap.Data) {
			existingConfigMap.Data = desiredConfigMap.Data
			logger.Info("Updating ConfigMap.", "ConfigMap", configMapName)
			if err := r.Update(ctx, existingConfigMap); err != nil {
				logger.Error(err, "Failed to update ConfigMap.")
				return err
			}
		}
	}

	return nil
}

// reconcileService creates or updates the Service for FerretDB.
func (r *FerretDBReconciler) reconcileService(ctx context.Context, ferretdb *ferretdbiov1alpha1.FerretDB, logger logr.Logger) (*corev1.Service, error) {
	serviceName := ferretdb.Name

	// Define the service
	desiredService := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      serviceName,
			Namespace: ferretdb.Namespace,
			Labels:    r.getLabels(ferretdb),
		},
		Spec: corev1.ServiceSpec{
			Type:     ferretdb.Spec.ServiceType,
			Selector: r.getSelectorLabels(ferretdb),
			Ports: []corev1.ServicePort{
				{
					Name:     "mongo",
					Protocol: corev1.ProtocolTCP,
					Port:     ferretdb.Spec.Port,
					TargetPort: intstr.FromInt32(ferretdb.Spec.Port),
				},
			},
		},
	}

	// Set the owner reference
	if err := controllerutil.SetControllerReference(ferretdb, desiredService, r.Scheme); err != nil {
		logger.Error(err, "Failed to set owner reference on Service.")
		return nil, err
	}

	// Check if Service already exists
	existingService := &corev1.Service{}
	err := r.Get(ctx, types.NamespacedName{Name: serviceName, Namespace: ferretdb.Namespace}, existingService)
	if err != nil && apierrors.IsNotFound(err) {
		// Create new Service
		logger.Info("Creating new Service.", "Service", serviceName)
		if err := r.Create(ctx, desiredService); err != nil {
			logger.Error(err, "Failed to create Service.")
			return nil, err
		}
		return desiredService, nil
	} else if err != nil {
		logger.Error(err, "Failed to get Service.")
		return nil, err
	}

	// Update existing Service if needed
	if existingService.Spec.Type != desiredService.Spec.Type ||
		!reflect.DeepEqual(existingService.Spec.Selector, desiredService.Spec.Selector) ||
		!reflect.DeepEqual(existingService.Spec.Ports, desiredService.Spec.Ports) {
		existingService.Spec = desiredService.Spec
		logger.Info("Updating Service.", "Service", serviceName)
		if err := r.Update(ctx, existingService); err != nil {
			logger.Error(err, "Failed to update Service.")
			return nil, err
		}
	}

	return existingService, nil
}

// reconcileDeployment creates or updates the Deployment for FerretDB.
func (r *FerretDBReconciler) reconcileDeployment(ctx context.Context, ferretdb *ferretdbiov1alpha1.FerretDB, logger logr.Logger) (*appsv1.Deployment, error) {
	deploymentName := ferretdb.Name

	// Build environment variables
	envVars := []corev1.EnvVar{
		{
			Name: "FERRETDB_HANDLER",
			ValueFrom: &corev1.EnvVarSource{
				ConfigMapKeyRef: &corev1.ConfigMapKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{
						Name: ferretdb.Name,
					},
					Key: "FERRETDB_HANDLER",
				},
			},
		},
		{
			Name:  "FERRETDB_POSTGRESQL_URL",
			Value: ferretdb.Spec.PostgreSQL.URL,
		},
		{
			Name: "FERRETDB_LOG_LEVEL",
			ValueFrom: &corev1.EnvVarSource{
				ConfigMapKeyRef: &corev1.ConfigMapKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{
						Name: ferretdb.Name,
					},
					Key: "FERRETDB_LOG_LEVEL",
				},
			},
		},
		{
			Name: "FERRETDB_TELEMETRY",
			ValueFrom: &corev1.EnvVarSource{
				ConfigMapKeyRef: &corev1.ConfigMapKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{
						Name: ferretdb.Name,
					},
					Key: "FERRETDB_TELEMETRY",
				},
			},
		},
	}

	// Add TLS environment variables if configured
	if ferretdb.Spec.TLSCertPath != "" {
		envVars = append(envVars, corev1.EnvVar{
			Name:  "FERRETDB_LISTEN_TLS_CERT_FILE",
			Value: ferretdb.Spec.TLSCertPath,
		})
	}
	if ferretdb.Spec.TLSKeyPath != "" {
		envVars = append(envVars, corev1.EnvVar{
			Name:  "FERRETDB_LISTEN_TLS_KEY_FILE",
			Value: ferretdb.Spec.TLSKeyPath,
		})
	}
	if ferretdb.Spec.TLSCAPath != "" {
		envVars = append(envVars, corev1.EnvVar{
			Name:  "FERRETDB_LISTEN_TLS_CA_FILE",
			Value: ferretdb.Spec.TLSCAPath,
		})
	}

	// Add auth setting
	authValue := "true"
	if !ferretdb.Spec.Auth {
		authValue = "false"
	}
	envVars = append(envVars, corev1.EnvVar{
		Name:  "FERRETDB_AUTH",
		Value: authValue,
	})

	// Add PostgreSQL password from secret if configured
	if ferretdb.Spec.PostgreSQL.SecretRef != "" {
		envVars = append(envVars, corev1.EnvVar{
			Name: "FERRETDB_POSTGRESQL_PASSWORD",
			ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{
						Name: ferretdb.Spec.PostgreSQL.SecretRef,
					},
					Key: "password",
				},
			},
		})
	}

	// Add user-specified environment variables
	envVars = append(envVars, ferretdb.Spec.EnvVars...)

	// Build the deployment
	replicas := ferretdb.Spec.Replicas
	desiredDeployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      deploymentName,
			Namespace: ferretdb.Namespace,
			Labels:    r.getLabels(ferretdb),
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
			Selector: &metav1.LabelSelector{
				MatchLabels: r.getSelectorLabels(ferretdb),
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels:      r.getPodLabels(ferretdb),
					Annotations: ferretdb.Spec.PodAnnotations,
				},
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{
							Name:  "ferretdb",
							Image: ferretdb.Spec.Image,
							Ports: []corev1.ContainerPort{
								{
									Name:          "mongo",
									ContainerPort: ferretdb.Spec.Port,
									Protocol:      corev1.ProtocolTCP,
								},
								{
									Name:          "debug",
									ContainerPort: ferretdb.Spec.DebugPort,
									Protocol:      corev1.ProtocolTCP,
								},
							},
							Env: envVars,
							LivenessProbe: &corev1.Probe{
								InitialDelaySeconds: 30,
								PeriodSeconds:       10,
								TimeoutSeconds:      5,
								FailureThreshold:    3,
								ProbeHandler: corev1.ProbeHandler{
									TCPSocket: &corev1.TCPSocketAction{
										Port: intstr.FromInt32(ferretdb.Spec.Port),
									},
								},
							},
							ReadinessProbe: &corev1.Probe{
								InitialDelaySeconds: 10,
								PeriodSeconds:       5,
								TimeoutSeconds:      3,
								FailureThreshold:    3,
								ProbeHandler: corev1.ProbeHandler{
									TCPSocket: &corev1.TCPSocketAction{
										Port: intstr.FromInt32(ferretdb.Spec.Port),
									},
								},
							},
						},
					},
					ImagePullSecrets: ferretdb.Spec.ImagePullSecrets,
					NodeSelector:     ferretdb.Spec.NodeSelector,
					Tolerations:      ferretdb.Spec.Tolerations,
					Affinity:         ferretdb.Spec.Affinity,
				},
			},
		},
	}

	// Add resources if specified
	if ferretdb.Spec.Resources != nil {
		desiredDeployment.Spec.Template.Spec.Containers[0].Resources = *ferretdb.Spec.Resources
	}

	// Set the owner reference
	if err := controllerutil.SetControllerReference(ferretdb, desiredDeployment, r.Scheme); err != nil {
		logger.Error(err, "Failed to set owner reference on Deployment.")
		return nil, err
	}

	// Check if Deployment already exists
	existingDeployment := &appsv1.Deployment{}
	err := r.Get(ctx, types.NamespacedName{Name: deploymentName, Namespace: ferretdb.Namespace}, existingDeployment)
	if err != nil && apierrors.IsNotFound(err) {
		// Create new Deployment
		logger.Info("Creating new Deployment.", "Deployment", deploymentName)
		if err := r.Create(ctx, desiredDeployment); err != nil {
			logger.Error(err, "Failed to create Deployment.")
			return nil, err
		}
		return desiredDeployment, nil
	} else if err != nil {
		logger.Error(err, "Failed to get Deployment.")
		return nil, err
	}

	// Update existing Deployment if needed
	if !reflect.DeepEqual(existingDeployment.Spec.Selector, desiredDeployment.Spec.Selector) ||
		existingDeployment.Spec.Replicas != desiredDeployment.Spec.Replicas ||
		!reflect.DeepEqual(existingDeployment.Spec.Template.Spec, desiredDeployment.Spec.Template.Spec) {
		existingDeployment.Spec = desiredDeployment.Spec
		logger.Info("Updating Deployment.", "Deployment", deploymentName)
		if err := r.Update(ctx, existingDeployment); err != nil {
			logger.Error(err, "Failed to update Deployment.")
			return nil, err
		}
	}

	return existingDeployment, nil
}

// updateStatus updates the FerretDB status.
func (r *FerretDBReconciler) updateStatus(ctx context.Context, ferretdb *ferretdbiov1alpha1.FerretDB, deployment *appsv1.Deployment, service *corev1.Service, logger logr.Logger) error {
	// Update status fields
	ferretdb.Status.Replicas = *deployment.Spec.Replicas
	ferretdb.Status.ReadyReplicas = deployment.Status.ReadyReplicas
	ferretdb.Status.ServiceName = service.Name

	// Check if deployment is ready
	if deployment.Status.ReadyReplicas == *deployment.Spec.Replicas && deployment.Status.ReadyReplicas > 0 {
		ferretdb.Status.Ready = true
		ferretdb.SetCondition(ferretdbiov1alpha1.ConditionReady, metav1.ConditionTrue,
			ferretdbiov1alpha1.ReasonAvailable, "FerretDB is available")
	} else {
		ferretdb.Status.Ready = false
		ferretdb.SetCondition(ferretdbiov1alpha1.ConditionReady, metav1.ConditionFalse,
			ferretdbiov1alpha1.ReasonUnavailable, "FerretDB is not available")
	}

	// Update the status
	if err := r.Status().Update(ctx, ferretdb); err != nil {
		logger.Error(err, "Failed to update FerretDB status.")
		return err
	}

	return nil
}

// handleDeletion handles the deletion of a FerretDB instance.
func (r *FerretDBReconciler) handleDeletion(ctx context.Context, ferretdb *ferretdbiov1alpha1.FerretDB, logger logr.Logger) (ctrl.Result, error) {
	logger.Info("Handling FerretDB deletion.", "Name", ferretdb.Name)

	// Check if we need to clean up resources
	if controllerutil.ContainsFinalizer(ferretdb, FinalizerName) {
		// Note: In a production operator, you might want to clean up
		// resources here. For now, we just remove the finalizer.

		// Remove finalizer
		controllerutil.RemoveFinalizer(ferretdb, FinalizerName)
		if err := r.Update(ctx, ferretdb); err != nil {
			logger.Error(err, "Failed to remove finalizer from FerretDB.")
			return ctrl.Result{}, err
		}
	}

	logger.Info("FerretDB deleted successfully.")
	return ctrl.Result{}, nil
}

// getLabels returns the labels for FerretDB resources.
func (r *FerretDBReconciler) getLabels(ferretdb *ferretdbiov1alpha1.FerretDB) map[string]string {
	return map[string]string{
		"app.kubernetes.io/name":       ferretdb.Name,
		"app.kubernetes.io/instance":   ferretdb.Name,
		"app.kubernetes.io/part-of":    "ferretdb",
		"app.kubernetes.io/managed-by": "ferretdb-operator",
		serviceNameLabel:               ferretdb.Name,
		componentLabel:                 "ferretdb",
	}
}

// getSelectorLabels returns the selector labels for FerretDB resources.
func (r *FerretDBReconciler) getSelectorLabels(ferretdb *ferretdbiov1alpha1.FerretDB) map[string]string {
	return map[string]string{
		serviceNameLabel: ferretdb.Name,
		componentLabel:   "ferretdb",
	}
}

// getPodLabels returns the labels for FerretDB pods.
func (r *FerretDBReconciler) getPodLabels(ferretdb *ferretdbiov1alpha1.FerretDB) map[string]string {
	labels := r.getLabels(ferretdb)
	for k, v := range r.getSelectorLabels(ferretdb) {
		labels[k] = v
	}
	return labels
}

// SetupWithManager sets up the controller with the Manager.
func (r *FerretDBReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&ferretdbiov1alpha1.FerretDB{}).
		Owns(&appsv1.Deployment{}).
		Owns(&corev1.Service{}).
		Owns(&corev1.ConfigMap{}).
		Watches(&source.Kind{Type: &autoscalingv1.HorizontalPodAutoscaler{}}, &handler.EnqueueRequestsFromMapFunc{
			ToRequests: handler.ToRequestsFunc(func(o handler.MapObject) []reconcile.Request {
				// Watch for HPA changes
				return nil
			}),
		}).
		Complete(r)
}
