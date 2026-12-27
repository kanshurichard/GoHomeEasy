# Set up your subscription endpoint

[Chinese walkthrough](CLOUD.md) · [Back to the quick start](../README.md)

Choose one service. **Outside mainland China, start with Cloudflare** when both networks can reach workers.dev. **For mainland China, try AWS in Singapore** (`ap-southeast-1`). Reuse a working custom endpoint if you have one. Neither provider requires your own domain. Check billing before you confirm. Keep provider credentials, subscription keys, URLs and QR codes private.

## Cloudflare Workers

1. [Sign up](https://dash.cloudflare.com/sign-up), verify the email and open Workers & Pages. Check or configure [Your subdomain](https://developers.cloudflare.com/workers/configuration/routing/workers-dev/).
2. Search the dashboard for [Copy account ID](https://developers.cloudflare.com/fundamentals/account/find-account-and-zone-ids/). Paste the 32-character account ID into the wizard.
3. Open [API Tokens](https://dash.cloudflare.com/profile/api-tokens), choose **Create token**, give it a name and start from scratch with an account policy. Limit it to the target account. Give **Workers Scripts** and **Workers KV Storage** edit access. Set a short expiration and [create the token](https://developers.cloudflare.com/fundamentals/api/get-started/create-token/). Copy it immediately. Avoid the Global API Key.
4. Select Cloudflare in step 3 or CLI **4 → 5**, enter the account ID and token, and review the Worker and KV creation request. Revoke the deployment token once connected.

## AWS Lambda

1. [Create an AWS account](https://aws.amazon.com/) and complete the [email, payment and phone checks](https://docs.aws.amazon.com/accounts/latest/reference/manage-acct-creating.html). Wait for activation, [secure the root user with MFA](https://docs.aws.amazon.com/IAM/latest/UserGuide/enable-virt-mfa-for-root.html) and [set a budget alert](https://docs.aws.amazon.com/cost-management/latest/userguide/budgets-create.html). Use an authorized everyday identity. Never create root access keys.
2. For a first setup, choose the **AWS console template** option. Save the two generated subscription keys in a password manager. In the Singapore region open CloudFormation → Create stack → With new resources. [Upload a template file](https://docs.aws.amazon.com/AWSCloudFormation/latest/UserGuide/cfn-using-console-create-stack-template.html) and select [GoHomeEasy-AWS.json](GoHomeEasy-AWS.json). Name the stack, enter WriteKey and ReadKey, review the resources and IAM role, then submit. Once CREATE_COMPLETE appears, copy **Outputs → URL** into the wizard and connect. This path keeps AWS account credentials off the router.
3. For automatic provisioning instead, choose AWS or CLI **4 → 6**. In your AWS access portal expand the account and select **Access keys** next to the authorized role. Copy [all three temporary values](https://docs.aws.amazon.com/singlesignon/latest/userguide/howtogetcredentials.html) into Access Key ID, Secret Access Key and Session Token. A dedicated [IAM user](https://docs.aws.amazon.com/IAM/latest/UserGuide/id_credentials_access-keys.html) uses the first two fields only. Remove the deployment keys afterwards. Deployment requires permission to create and inspect the stack, provision and roll back its resources, and pass the execution role to Lambda.

## Verify and clean up

Wait for at least one synced node. Scan the private subscription QR code from your client or paste its link. The default is a Clash/Mihomo proxy provider. Turn off Wi-Fi and test your home LAN. Automatic setup stores a private `ghe-*.json` receipt with the endpoint and subscription keys. On failure, check for matching resources before retrying. Disconnecting the router leaves cloud resources intact. When retiring a deployment, delete the corresponding Worker and KV namespace or delete the CloudFormation stack in the original region. Check for remaining resources and billing.
