locals {
  eks_audit_log_groups = { for name in var.eks_cluster_names : name => "/aws/eks/${name}/cluster" }
}

resource "aws_lambda_permission" "eks_invoke" {
  for_each      = local.eks_audit_log_groups
  statement_id  = "AllowExecutionFromEKS_${each.key}"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.main.function_name
  principal     = "logs.${var.aws_region}.amazonaws.com"
  source_arn    = "arn:aws:logs:${var.aws_region}:${var.aws_account_id}:log-group:${each.value}:*"
}

resource "aws_cloudwatch_log_subscription_filter" "eks_audit" {
  for_each        = local.eks_audit_log_groups
  name            = "EKS_CloudwatchLogTrigger_${each.key}"
  log_group_name  = each.value
  filter_pattern  = "{ $.apiVersion = \"audit.k8s.io/v1\" && ($.verb = \"create\" || $.verb = \"update\" || $.verb = \"delete\" || $.verb = \"patch\") }"
  destination_arn = aws_lambda_function.main.arn

  depends_on = [aws_lambda_permission.eks_invoke]
}
