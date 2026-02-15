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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// GroupVersion is the API group version used by FerretDB operator.
var GroupVersion = "ferretdb.io/v1alpha1"

// FerretDB condition types.
const (
	// ConditionReady indicates the FerretDB instance is ready.
	ConditionReady = "Ready"

	// ConditionAvailable indicates the FerretDB instance is available.
	ConditionAvailable = "Available"
)

// FerretDB condition reasons.
const (
	// ReasonAvailable indicates the FerretDB instance is available.
	ReasonAvailable = "Available"

	// ReasonUnavailable indicates the FerretDB instance is unavailable.
	ReasonUnavailable = "Unavailable"

	// ReasonReconciling indicates the FerretDB instance is being reconciled.
	ReasonReconciling = "Reconciling"

	// ReasonInitializing indicates the FerretDB instance is being initialized.
	ReasonInitializing = "Initializing"
)

// GetConditions returns the status conditions.
func (f *FerretDB) GetConditions() []metav1.Condition {
	return f.Status.Conditions
}

// SetCondition sets a condition in the status.
func (f *FerretDB) SetCondition(conditionType string, status metav1.ConditionStatus, reason, message string) {
	condition := metav1.Condition{
		Type:               conditionType,
		Status:             status,
		LastTransitionTime: metav1.Now(),
		Reason:             reason,
		Message:            message,
	}

	for i, c := range f.Status.Conditions {
		if c.Type == conditionType {
			if c.Status != status {
				f.Status.Conditions[i] = condition
			}
			return
		}
	}

	f.Status.Conditions = append(f.Status.Conditions, condition)
}

// RemoveCondition removes a condition from the status.
func (f *FerretDB) RemoveCondition(conditionType string) {
	newConditions := make([]metav1.Condition, 0, len(f.Status.Conditions))
	for _, c := range f.Status.Conditions {
		if c.Type != conditionType {
			newConditions = append(newConditions, c)
		}
	}
	f.Status.Conditions = newConditions
}
