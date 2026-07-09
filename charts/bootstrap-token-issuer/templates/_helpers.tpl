{{- define "bootstrap-token-issuer.name" -}}
bastion-token-issuer
{{- end -}}

{{- define "bootstrap-token-issuer.fullname" -}}
bastion-token-issuer
{{- end -}}

{{- define "bootstrap-token-issuer.serviceAccountName" -}}
{{- if .Values.serviceAccount.name -}}
{{- .Values.serviceAccount.name -}}
{{- else if .Values.serviceAccount.create -}}
{{- include "bootstrap-token-issuer.fullname" . -}}
{{- else -}}
{{- fail "serviceAccount.name must be set when serviceAccount.create=false" -}}
{{- end -}}
{{- end -}}

{{- define "bootstrap-token-issuer.configMapName" -}}
{{- if .Values.configMap.name -}}
{{- .Values.configMap.name -}}
{{- else if .Values.configMap.enabled -}}
{{- include "bootstrap-token-issuer.fullname" . -}}
{{- else -}}
{{- fail "configMap.name must be set when configMap.enabled=false" -}}
{{- end -}}
{{- end -}}

{{- define "bootstrap-token-issuer.rbacRoleName" -}}
{{- .Values.rbac.roleName -}}
{{- end -}}

{{- define "bootstrap-token-issuer.rbacBindingName" -}}
{{- .Values.rbac.bindingName -}}
{{- end -}}

{{- define "bootstrap-token-issuer.rbacBindingSubject" -}}
serviceaccount-{{ .Release.Namespace }}-{{ include "bootstrap-token-issuer.serviceAccountName" . }}
{{- end -}}
