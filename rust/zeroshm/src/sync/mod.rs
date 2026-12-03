//! Synchronization primitives for cross-process coordination.
//!
//! Provides semaphore, mutex, once, barrier, latch, rwlock, event, monitor,
//! and signal primitives stored in shared memory, enabling coordination
//! between multiple processes.

pub mod barrier;
pub mod event;
pub mod latch;
pub mod monitor;
pub mod mutex;
pub mod once;
pub mod rwlock;
pub mod semaphore;
pub mod signal;

pub use barrier::Barrier;
pub use event::{Event, EventMode};
pub use latch::Latch;
pub use monitor::{Monitor, MonitorGuard};
pub use mutex::{Mutex, MutexGuard};
pub use once::Once;
pub use rwlock::{RWLock, RwLockReadGuard, RwLockWriteGuard};
pub use semaphore::Semaphore;
pub use signal::Signal;
