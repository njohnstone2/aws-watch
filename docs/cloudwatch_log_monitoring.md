# Cloudwatch Log Monitoring
The following guides outline how to setup some common monitoring for cloudwatch logs

## Cloudtrail management logs
https://docs.aws.amazon.com/awscloudtrail/latest/userguide/monitor-cloudtrail-log-files-with-cloudwatch-logs.html

## EKS audit logs
https://docs.aws.amazon.com/eks/latest/userguide/control-plane-logs.html

Enable `audit` control plane logging on the cluster so EKS creates the
`/aws/eks/<cluster>/cluster` log group. Add the cluster name to `eks_cluster_names` in
your tfvars; Terraform creates a CloudWatch Logs subscription filter for mutating audit
verbs (`create`, `update`, `delete`, `patch`) and a Lambda invoke permission scoped to
that log group. Subscribers must list `EKS` (or `*`) in their destination `sources` to receive
those events. A local replay fixture is available at `testdata/eks_audit.json`.
