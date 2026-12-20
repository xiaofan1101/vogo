package attachment

// These hooks exist only in the system test binary. They let external-package
// lifecycle tests exercise the attachment worker alongside the recycle service.
var (
	TestEncodeAttachmentObjectLocator                     = EncodeAttachmentObjectLocator
	TestDeleteAttachmentObjectByLocatorOutsideTransaction = DeleteAttachmentObjectByLocatorOutsideTransaction
	TestFinalizeAttachmentPurgeTx                         = finalizeAttachmentPurgeTx
	TestClaimAttachmentDeleteQueueItem                    = Default().ClaimAttachmentDeleteQueueItem
	TestFinishAttachmentDeleteQueueItem                   = Default().finishAttachmentDeleteQueueItem
	TestStoreAttachmentSource                             = Default().storeAttachmentSource
)

const TestAttachmentQueueStatusProcessing = attachmentQueueStatusProcessing
