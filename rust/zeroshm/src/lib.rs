//! ZeroSHM - Zero-copy shared memory
//!
//! Rust implementation of the ZeroSHM binary format specification.
//! Provides zero-copy data sharing between processes via shared memory.

pub mod array;
pub mod codata;
pub mod constants_generated;
pub mod error;
pub mod hash;
pub mod latest;
pub mod layout;
pub mod map;
pub mod memory;
mod platform;
pub mod pool;
pub mod queue;
pub mod ring;
pub mod set;
pub mod stack;
pub mod sync;
pub mod table;

pub use array::{Array, Pod};
pub use codata::{Channel, Future, Lazy, Stream};
pub use error::{Result, ZeroShmError};
pub use hash::hash_name;
pub use latest::Latest;
pub use map::{Entry, Map, MapIter};
pub use memory::Memory;
pub use pool::{Pool, PoolSlot};
pub use queue::Queue;
pub use ring::Ring;
pub use set::Set;
pub use stack::Stack;
pub use sync::{
    Barrier, Event, EventMode, Latch, Monitor, MonitorGuard, Mutex, MutexGuard, Once, RWLock,
    RwLockReadGuard, RwLockWriteGuard, Semaphore, Signal,
};
pub use table::{TableEntryView, TableHeaderInfo};
