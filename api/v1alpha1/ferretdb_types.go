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

package v1alpha1

import (
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// FerretDBSpec defines the desired state of FerretDB
type FerretDBSpec struct {
	// Image is the FerretDB container image.
	// +optional
	// +kubebuilder:default="ghcr.io/ferretdb/ferretdb:latest"
	Image string `json:"image,omitempty"`

	// Replicas is the number of FerretDB pods to deploy.
	// +optional
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:default=1
	Replicas int32 `json:"replicas,omitempty"`

	// PostgreSQL contains the PostgreSQL backend configuration.
	// +required
	PostgreSQL PostgreSQLConfig `json:"postgresql"`

	// Port is the MongoDB protocol port number.
	// +optional
	// +kubebuilder:validation:Minimum=1024
	// +kubebuilder:validation:Maximum=65535
	// +kubebuilder:default=27017
	Port int32 `json:"port,omitempty"`

	// DebugPort is the debug/metrics HTTP port number.
	// +optional
	// +kubebuilder:validation:Minimum=1024
	// +kubebuilder:validation:Maximum=65535
	// +kubebuilder:default=8088
	DebugPort int32 `json:"debugPort,omitempty"`

	// Handler specifies the backend handler (pg or sqlite).
	// +optional
	// +kubebuilder:validation:Enum={"pg","sqlite"}
	// +kubebuilder:default="pg"
	Handler string `json:"handler,omitempty"`

	// TLSCertPath is the path to the TLS certificate file.
	// +optional
	TLSCertPath string `json:"tlsCertPath,omitempty"`

	// TLSKeyPath is the path to the TLS key file.
	// +optional
	TLSKeyPath string `json:"tlsKeyPath,omitempty"`

	// TLSCAPath is the path to the TLS CA file.
	// +optional
	TLSCAPath string `json:"tlsCAPath,omitempty"`

	// Auth enables or disables authentication.
	// +optional
	// +kubebuilder:default=true
	Auth bool `json:"auth,omitempty"`

	// LogLevel specifies the log level.
	// +optional
	// +kubebuilder:validation:Enum={"debug","info","warn","error"}
	// +kubebuilder:default="info"
	LogLevel string `json:"logLevel,omitempty"`

	// Telemetry enables or disables telemetry.
	// +optional
	// +kubebuilder:validation:Enum={"true","false","undecided"}
	// +kubebuilder:default="undecided"
	Telemetry string `json:"telemetry,omitempty"`

	// EnvVars adds additional environment variables to the FerretDB container.
	// +optional
	EnvVars []corev1.EnvVar `json:"envVars,omitempty"`

	// Resources specifies the resource requirements for the FerretDB container.
	// +optional
	Resources *corev1.ResourceRequirements `json:"resources,omitempty"`

	// PodAnnotations adds additional annotations to the FerretDB pods.
	// +optional
	PodAnnotations map[string]string `json:"podAnnotations,omitempty"`

	// NodeSelector is a selector which must be true for the pod to fit on a node.
	// +optional
	NodeSelector map[string]string `json:"nodeSelector,omitempty"`

	// Tolerations allows the pod to be scheduled onto nodes with certain taints.
	// +optional
	Tolerations []corev1.Toleration `json:"tolerations,omitempty"`

	// Affinity specifies pod affinity/anti-affinity rules.
	// +optional
	Affinity *corev1.Affinity `json:"affinity,omitempty"`

	// ServiceType specifies the Kubernetes service type.
	// +optional
	// +kubebuilder:validation:Enum={ClusterIP,LoadBalancer,NodePort}
	// +kubebuilder:default=ClusterIP
	ServiceType corev1.ServiceType `json:"serviceType,omitempty"`

	// ImagePullSecrets specifies the secret to use when pulling the image.
	// +optional
	ImagePullSecrets []corev1.LocalObjectReference `json:"imagePullSecrets,omitempty"`
}

// PostgreSQLConfig contains the PostgreSQL backend configuration.
type PostgreSQLConfig struct {
	// URL is the PostgreSQL connection URL.
	// +required
	URL string `json:"url"`

	// SecretRef is the name of a secret containing the PostgreSQL password.
	// The secret must contain the key "password".
	// +optional
	SecretRef string `json:"secretRef,omitempty"`

	// TLSConfig contains optional TLS configuration for PostgreSQL.
	// +optional
	TLSConfig *PostgreSQLTLSConfig `json:"tlsConfig,omitempty"`
}

// PostgreSQLTLSConfig contains optional TLS configuration for PostgreSQL.
type PostgreSQLTLSConfig struct {
	// Enabled enables TLS for PostgreSQL connections.
	// +optional
	// +kubebuilder:default=false
	Enabled bool `json:"enabled,omitempty"`

	// SecretRef is the name of a secret containing the PostgreSQL CA certificate.
	// The secret must contain the key "ca.crt".
	// +optional
	SecretRef string `json:"secretRef,omitempty"`
}

// FerretDBStatus defines the observed state of FerretDB
type FerretDBStatus struct {
	// Ready indicates whether FerretDB is ready.
	Ready bool `json:"ready,omitempty"`

	// Replicas is the current number of replicas.
	Replicas int32 `json:"replicas,omitempty"`

	// ReadyReplicas is the number of ready replicas.
	ReadyReplicas int32 `json:"readyReplicas,omitempty"`

	// Conditions represents the latest available observations.
	Conditions []metav1.Condition `json:"conditions,omitempty"`

	// ServiceName is the name of the Kubernetes service.
	ServiceName string `json:"serviceName,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:subresource:scale:specpath=.spec.replicas,statuspath=.status.replicas
// +kubebuilder:printcolumn:name="Ready",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="Replicas",type="integer",JSONPath=".spec.replicas"
// +kubebuilder:printcolumn:name="Ready Replicas",type="integer",JSONPath=".status.readyReplicas"
// +kubebuilder:printcolumn:name="Age",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:resource:shortName=fdb
type FerretDB struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   FerretDBSpec   `json:"spec,omitempty"`
	Status FerretDBStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true
type FerretDBList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []FerretDB `json:"items"`
}

func init() {
	SchemeBuilder.Register(&FerretDB{}, &FerretDBList{})
}
