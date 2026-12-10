package attachment

// These hooks exist only in the system test binary. They let external-package
// lifecycle tests exercise the attachment worker alongside the recycle service.
var (
	TestEncodeAttachmentObjectLocator                     = EncodeAttachmentObjectLocator
	TestDeleteAttachmentObjectByLocatorOutsideTransaction = DeleteAttachmentObjectByLocatorOutsideTransaction
	TestFinalizeAttachmentPurgeTx                         = finalizeAttachmentPurgeTx
	TestClaimAttachmentDeleteQueueItem                    = Attachment().ClaimAttachmentDeleteQueueItem
	TestFinishAttachmentDeleteQueueItem                   = Attachment().finishAttachmentDeleteQueueItem
	TestStoreAttachmentSource                             = Attachment().storeAttachmentSource
)

const TestAttachmentQueueStatusProcessing = attachmentQueueStatusProcessing
